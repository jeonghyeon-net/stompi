package tuner

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

func cents(a, b float64) float64 { return 1200 * math.Log2(a/b) }

func midi(f, reference float64) int { return 69 + int(math.Round(cents(f, reference)/100)) }

// tone sums harmonics of f with the amplitudes given, each decaying faster
// than the one below, as on a plucked string. stretch makes the string stiff:
// harmonic n is at n·f·√(1 + stretch·n²).
func tone(f, seconds float64, amplitudes []float64, stretch float64, seed int64) []float32 {
	random := rand.New(rand.NewSource(seed))
	phases := make([]float64, len(amplitudes))
	for i := range phases {
		phases[i] = random.Float64() * 2 * math.Pi
	}
	x := make([]float32, int(seconds*rate))
	for i := range x {
		t, s := float64(i)/rate, 0.0
		for h, a := range amplitudes {
			n := float64(h + 1)
			fh := n * f * math.Sqrt(1+stretch*n*n)
			if a == 0 || fh > 20000 {
				continue
			}
			s += a * math.Exp(-t*(0.7+0.4*float64(h))) * math.Sin(2*math.Pi*fh*t+phases[h])
		}
		x[i] = float32(0.3 * s * min(1, t/0.002))
	}
	return x
}

func harmonics(n int, fundamental float64) []float64 {
	a := make([]float64, n)
	for i := range a {
		a[i] = 1 / float64(i+1)
	}
	a[0] = fundamental
	return a
}

// sine is a steady sine with a random phase.
func sine(f, seconds float64, seed int64) []float32 {
	phase := rand.New(rand.NewSource(seed)).Float64() * 2 * math.Pi
	x := make([]float32, int(seconds*rate))
	for i := range x {
		x[i] = float32(0.3 * math.Sin(2*math.Pi*f*float64(i)/rate+phase))
	}
	return x
}

// strum is a Karplus-Strong string tuned by an allpass, and the frequency it
// truly rings at, from the phase delay of its loop.
func strum(f, seconds float64, seed int64) ([]float32, float64) {
	random := rand.New(rand.NewSource(seed))
	p := rate / f
	n := int(p - 0.6)
	d := p - 0.5 - float64(n)
	c := (1 - d) / (1 + d)
	line := make([]float64, n)
	for i := range line {
		line[i] = random.Float64()*2 - 1
	}
	x := make([]float32, int(seconds*rate))
	g := math.Pow(0.001, 1/(f*3))
	at, previous, ax, ay := 0, 0.0, 0.0, 0.0
	for i := range x {
		v := line[at]
		average := g * 0.5 * (v + previous)
		previous = v
		y := c*average + ax - c*ay
		ax, ay = average, y
		line[at] = y
		at = (at + 1) % n
		x[i] = float32(0.5 * v)
	}
	w := 2 * math.Pi * f / rate
	for range 50 {
		phase := math.Atan2(-math.Sin(w), c+math.Cos(w)) - math.Atan2(-c*math.Sin(w), 1+c*math.Cos(w))
		w = 2 * math.Pi / (float64(n) + 0.5 - phase/w)
	}
	return x, w * rate / (2 * math.Pi)
}

func noisy(x []float32, snr float64, seed int64) []float32 {
	random := rand.New(rand.NewSource(seed))
	e := 0.0
	for _, v := range x {
		e += float64(v) * float64(v)
	}
	level := math.Sqrt(e/float64(len(x))) * math.Pow(10, -snr/20)
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = v + float32(random.NormFloat64()*level)
	}
	return y
}

type result struct {
	first     float64 // ms to the first note
	worst     float64 // largest error after 300 ms, in cents
	low, high float64 // of the cents shown after 300 ms
	octaves   int     // notes shown more than six semitones off
	notes     int     // readings with a note
	readings  []reading
}

// listen runs x through an analyzer; truth gives the frequency at a time in
// seconds.
func listen(x []float32, truth func(float64) float64, reference float64) result {
	a := newAnalyzer(reference)
	r := result{first: -1, low: math.Inf(1), high: math.Inf(-1)}
	for i, v := range x {
		if !a.step(v) {
			continue
		}
		r.readings = append(r.readings, a.now)
		if a.now.note < 0 {
			continue
		}
		r.notes++
		ms := float64(i+1) / rate * 1000
		if r.first < 0 {
			r.first = ms
		}
		f := truth(ms / 1000)
		e := cents(a.now.frequency, f)
		if math.Abs(e) > 600 || a.now.note != midi(f, reference) && math.Abs(cents(f, reference)-100*float64(midi(f, reference)-69)) < 40 {
			r.octaves++
		}
		if ms > 300 {
			r.worst = max(r.worst, math.Abs(e))
			r.low, r.high = min(r.low, a.now.cents), max(r.high, a.now.cents)
		}
	}
	return r
}

func steady(f float64) func(float64) float64 { return func(float64) float64 { return f } }

// check fails unless the note is found within accuracy cents, with no octave
// error, and in time: 72 ms from 80 Hz up and 122 ms below. A note shows
// after two readings agree on it, one step of 10.7 ms after the first.
func check(t *testing.T, name string, f float64, r result, accuracy float64) {
	t.Helper()
	late := 72.0
	if f < 80 {
		late = 122
	}
	if r.first < 0 || r.first > late || r.worst > accuracy || r.octaves > 0 {
		t.Errorf("%s %.2f Hz: first %.1f ms, error %.3f cents, %d octave errors", name, f, r.first, r.worst, r.octaves)
	}
}

func TestSines(t *testing.T) {
	worst, steadiness := 0.0, 0.0
	for _, reference := range []float64{435, 440, 445} {
		for note := 21; note <= 88; note++ {
			f := reference * math.Pow(2, (float64(note-69)*100+[]float64{0, 17, -23, 41}[note%4])/1200)
			r := listen(sine(f, 0.6, int64(note)), steady(f), reference)
			check(t, "sine", f, r, 0.5)
			if r.notes > 0 && r.readings[len(r.readings)-1].note != note {
				t.Errorf("sine %.2f Hz at A4 = %v: note %d, not %d", f, reference, r.readings[len(r.readings)-1].note, note)
			}
			worst, steadiness = max(worst, r.worst), max(steadiness, r.high-r.low)
		}
	}
	t.Logf("sines A0 to E6: error up to %.3f cents, shown cents move %.3f", worst, steadiness)
}

// TestOffset plays notes over an offset of 0.1 that was there before them, as
// the converter's would be.
func TestOffset(t *testing.T) {
	for _, f := range []float64{27.5, 32.7, 41.2, 110, 1318.51} {
		x := append(make([]float32, rate/4), sine(f, 0.6, 15)...)
		for i := range x {
			x[i] += 0.1
		}
		a, worst := newAnalyzer(440), 0.0
		for i, v := range x {
			if a.step(v) && i > rate*55/100 {
				worst = max(worst, math.Abs(cents(a.now.frequency, f)))
			}
		}
		if worst > 0.5 {
			t.Errorf("%.2f Hz over an offset: %.3f cents off", f, worst)
		}
	}
}

func TestPlucks(t *testing.T) {
	for _, f := range []float64{27.5, 30.87, 41.2, 55, 82.41, 110, 146.83, 196, 246.94, 329.63, 659.26, 987.77, 1318.51} {
		r := listen(tone(f, 1, harmonics(12, 1), 0, 1), steady(f), 440)
		check(t, "pluck", f, r, 0.5)
		t.Logf("pluck %7.2f Hz: first %5.1f ms, error %.3f cents", f, r.first, r.worst)
	}
}

func TestStrings(t *testing.T) {
	for _, f := range []float64{27.5, 30.87, 41.2, 46.25, 55, 61.74, 82.41, 110, 146.83, 196, 246.94, 329.63, 659.26, 1318.51} {
		x, truth := strum(f, 1.5, 4)
		r := listen(x, steady(truth), 440)
		check(t, "Karplus-Strong", truth, r, 0.5)
		t.Logf("Karplus-Strong %7.2f Hz: first %5.1f ms, error %.3f cents", f, r.first, r.worst)
	}
}

func TestMissingFundamental(t *testing.T) {
	for _, f := range []float64{27.5, 30.87, 41.2, 55, 82.41} {
		for _, fundamental := range []float64{0, 0.05, 0.1} {
			check(t, "missing fundamental", f, listen(tone(f, 1, harmonics(16, fundamental), 0, 2), steady(f), 440), 0.5)
		}
	}
	for _, f := range []float64{41.2, 82.41, 110, 196} {
		check(t, "second harmonic", f, listen(tone(f, 1, []float64{0.3, 1, 0.1, 0.6, 0.05, 0.3}, 0, 3), steady(f), 440), 0.5)
	}
}

// TestStiffStrings asks only for the right note: what a stiff string's true
// pitch is, is a matter of taste, and it moves as the high partials die.
func TestStiffStrings(t *testing.T) {
	for _, f := range []float64{30.87, 41.2, 82.41, 110, 329.63} {
		for _, stretch := range []float64{1e-4, 5e-4} {
			r := listen(tone(f, 1, harmonics(12, 1), stretch, 5), steady(f), 440)
			if r.first < 0 || r.worst > 25 || r.octaves > 0 || r.high-r.low > 10 {
				t.Errorf("stiff %.2f Hz, %v: first %.1f ms, off %.2f cents, moves %.2f, %d octave errors", f, stretch, r.first, r.worst, r.high-r.low, r.octaves)
			}
		}
	}
}

func TestNoise(t *testing.T) {
	for _, f := range []float64{41.2, 82.41, 329.63, 1318.51} {
		accuracy := 0.5
		if f < 80 {
			accuracy = 1
		}
		r := listen(noisy(tone(f, 1, harmonics(12, 1), 0, 6), 20, 7), steady(f), 440)
		check(t, "20 dB SNR", f, r, accuracy)
		t.Logf("20 dB SNR %7.2f Hz: error %.3f cents", f, r.worst)
	}
}

func TestNothing(t *testing.T) {
	random := rand.New(rand.NewSource(8))
	white, hum := make([]float32, rate), make([]float32, rate)
	for i := range white {
		white[i] = float32(random.NormFloat64() * 0.1)
		s := 2 * math.Pi * 60 * float64(i) / rate
		hum[i] = float32(0.001 * (math.Sin(s) + 0.5*math.Sin(3*s)))
	}
	for name, x := range map[string][]float32{"noise": white, "hum": hum, "silence": make([]float32, rate)} {
		if r := listen(x, steady(1), 440); r.notes > 0 {
			t.Errorf("%s: %d notes", name, r.notes)
		}
	}
}

func TestBroken(t *testing.T) {
	x := tone(110, 1.5, harmonics(12, 1), 0, 9)
	for i := 24000; i < 24064; i++ {
		x[i] = float32(math.NaN())
	}
	for i := 36000; i < 36010; i++ {
		x[i] = 1
	}
	r := listen(x, steady(110), 440)
	check(t, "broken", 110, r, 0.5)
	for _, n := range r.readings {
		if math.IsNaN(n.frequency) || n.note >= 0 && n.note != 45 {
			t.Fatalf("broken input shown as %+v", n)
		}
	}
}

func TestVibrato(t *testing.T) {
	const f = 196
	x, phase := make([]float32, rate), 0.0
	for i := range x {
		phase += 2 * math.Pi * f * math.Pow(2, 20*math.Sin(2*math.Pi*5.5*float64(i)/rate)/1200) / rate
		x[i] = float32(0.3*math.Sin(phase) + 0.15*math.Sin(2*phase) + 0.1*math.Sin(3*phase))
	}
	a, sum, n, low, high := newAnalyzer(440), 0.0, 0, math.Inf(1), math.Inf(-1)
	for i, v := range x {
		if a.step(v) && i > rate*3/10 {
			c := cents(a.now.frequency, f)
			sum, n, low, high = sum+c, n+1, min(low, c), max(high, c)
		}
	}
	if math.Abs(sum/float64(n)) > 1 || high-low > 10 {
		t.Errorf("vibrato of 40 cents shown off by %.2f on average, moving %.2f", sum/float64(n), high-low)
	}
}

// TestChanges plays one note after another and times how soon the second is
// shown within a cent.
func TestChanges(t *testing.T) {
	for _, c := range []struct{ from, to, fundamental, within float64 }{{82.41, 110, 1, 60}, {41.2, 30.87, 0.1, 120}} {
		x := append(tone(c.from, 0.5, harmonics(16, c.fundamental), 0, 10), tone(c.to, 0.8, harmonics(16, c.fundamental), 0, 11)...)
		a, settled := newAnalyzer(440), -1.0
		for i, v := range x {
			if !a.step(v) || i < rate/2 {
				continue
			}
			if math.Abs(cents(a.now.frequency, c.to)) < 1 {
				if settled < 0 {
					settled = float64(i-rate/2) / rate * 1000
				}
			} else {
				settled = -1
			}
		}
		if settled < 0 || settled > c.within {
			t.Errorf("%.2f to %.2f Hz: settled after %.1f ms", c.from, c.to, settled)
		}
		t.Logf("%.2f to %.2f Hz: settled after %.1f ms", c.from, c.to, settled)
	}
}

// TestGlide bends A2 up a semitone in a second: the note changes once.
func TestGlide(t *testing.T) {
	x, phase := make([]float32, 3*rate/2), 0.0
	for i := range x {
		bend := min(1, max(0, float64(i)/rate-0.25))
		phase += 2 * math.Pi * 110 * math.Pow(2, bend/12) / rate
		x[i] = float32(0.3*math.Sin(phase) + 0.1*math.Sin(2*phase))
	}
	changes, last := 0, -1
	for _, r := range listen(x, steady(110), 440).readings {
		if r.note >= 0 && r.note != last {
			changes, last = changes+1, r.note
		}
	}
	if changes != 2 || last != 46 {
		t.Errorf("a bend from 45 to 46 showed %d notes, the last %d", changes, last)
	}
}

func TestReferenceKeepsTheNote(t *testing.T) {
	a := newAnalyzer(440)
	for _, v := range tone(110, 0.6, harmonics(12, 1), 0, 12) {
		a.step(v)
	}
	before := a.now
	a.reference = 445
	a.show()
	if d := before.cents - a.now.cents - cents(445, 440); math.Abs(d) > 1e-9 || a.now.frequency != before.frequency {
		t.Errorf("A4 = 445 moved the cents by %v more than it should", d)
	}
}

func set(t *testing.T, tuner *Tuner, s *proto.TunerSettings) {
	t.Helper()
	if _, err := tuner.Set(context.Background(), s); err != nil {
		t.Fatal(err)
	}
}

func TestSet(t *testing.T) {
	muted := []bool{}
	tuner := New(func(on bool) { muted = append(muted, on) })
	for _, reference := range []float32{434.9, 445.1, float32(math.NaN())} {
		if _, err := tuner.Set(context.Background(), &proto.TunerSettings{On: true, Reference: reference}); err == nil {
			t.Errorf("reference %v taken", reference)
		}
	}
	set(t, tuner, &proto.TunerSettings{Mute: true})
	set(t, tuner, &proto.TunerSettings{On: true, Mute: true})
	if s := tuner.state.Get().Settings; s.Reference != 440 || !s.On {
		t.Errorf("settings %v", s)
	}
	set(t, tuner, &proto.TunerSettings{Reference: 441, Mute: true})
	if len(muted) != 3 || muted[0] || !muted[1] || muted[2] {
		t.Errorf("muted %v", muted)
	}
}

// TestTuner plays a note through Listen and watches what the phone is told.
func TestTuner(t *testing.T) {
	tuner := New(func(bool) {})
	set(t, tuner, &proto.TunerSettings{On: true, Reference: 440})
	ctx, cancel := context.WithCancel(context.Background())
	sent := make(chan []*proto.TunerState)
	go func() {
		var all []*proto.TunerState
		if err := tuner.state.Watch(ctx, func(s *proto.TunerState) error { all = append(all, s); return nil }); err != nil {
			t.Error(err)
		}
		sent <- all
	}()
	x := tone(110, 1, harmonics(12, 1), 0, 13)
	for i := 0; i < len(x); i += 64 {
		tuner.Listen(x[i : i+64])
		if i%512 == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for tuner.state.Get().Note != 45 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	set(t, tuner, &proto.TunerSettings{})
	time.Sleep(50 * time.Millisecond)
	cancel()
	all := <-sent
	if len(all) < 3 || len(all) > 25 {
		t.Errorf("told the phone %d times in a second", len(all))
	}
	heard := false
	for _, s := range all {
		heard = heard || s.Note == 45 && math.Abs(float64(s.Cents)) < 0.5
	}
	if last := all[len(all)-1]; !heard || last.Note != -1 || last.Settings.On {
		t.Errorf("heard %v, last %v", heard, last)
	}
}

func TestListenAllocates(t *testing.T) {
	tuner := New(func(bool) {})
	set(t, tuner, &proto.TunerSettings{On: true})
	defer set(t, tuner, &proto.TunerSettings{})
	block := sine(110, 64.0/rate, 1)
	if n := testing.AllocsPerRun(1000, func() { tuner.Listen(block) }); n != 0 {
		t.Errorf("Listen allocates %v times", n)
	}
}

// BenchmarkAnalysis reports the share of one core that the analysis of a
// low bass note, the dearest, takes.
func BenchmarkAnalysis(b *testing.B) {
	for _, f := range []float64{30.87, 41.2, 329.63} {
		x := tone(f, 1, harmonics(12, 1), 0, 14)
		b.Run(fmt.Sprint(f, " Hz"), func(b *testing.B) {
			a := newAnalyzer(440)
			for b.Loop() {
				for _, v := range x {
					a.step(v)
				}
			}
			b.ReportMetric(100*float64(b.Elapsed().Nanoseconds())/float64(b.N)/1e9, "%core")
		})
	}
}

// A quiet guitar, and one so loud that the converter clips it, still show
// their note: a clipped string keeps its pitch.
func TestLevels(t *testing.T) {
	for _, level := range []float64{0.01, 3} {
		x := tone(110, 1.5, harmonics(12, 1), 0, 9)
		for i := range x {
			x[i] = float32(max(-1, min(1, level*float64(x[i]))))
		}
		var e float64
		for _, v := range x {
			e += float64(v) * float64(v)
		}
		r := listen(x, steady(110), 440)
		check(t, fmt.Sprintf("at %.0f dBFS", 10*math.Log10(e/float64(len(x)))), 110, r, 0.5)
	}
}

// A low string whose reading slips an octave now and then, for less than
// 200 ms, keeps showing its own note.
func TestOvertoneSlips(t *testing.T) {
	a := newAnalyzer(440)
	shown := map[int]int{}
	for i := range 400 {
		hz := 73.42
		if i%25 >= 20 { // five readings of 10.7 ms in each 25
			hz *= []float64{2, 0.5, 3}[i/25%3]
		}
		a.track(hz, true)
		if i > 10 && a.now.note >= 0 {
			shown[a.now.note]++
		}
	}
	if len(shown) != 1 || shown[38] == 0 {
		t.Errorf("shown %v, only D2 (38) should be", shown)
	}
}
