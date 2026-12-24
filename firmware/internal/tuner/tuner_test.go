package tuner

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

func cents(frequency, reference float64) float64 { return 1200 * math.Log2(frequency/reference) }

func midi(frequency, reference float64) int {
	return 69 + int(math.Round(cents(frequency, reference)/100))
}

// tone sums harmonics of frequency with the amplitudes given, each decaying faster
// than the one below, as on a plucked string. stretch makes the string stiff:
// harmonic number is at number·frequency·√(1 + stretch·number²).
func tone(frequency, seconds float64, amplitudes []float64, stretch float64, seed int64) []float32 {
	random := rand.New(rand.NewSource(seed))
	phases := make([]float64, len(amplitudes))
	for i := range phases {
		phases[i] = random.Float64() * 2 * math.Pi
	}
	samples := make([]float32, int(seconds*rate))
	for i := range samples {
		at, sum := float64(i)/rate, 0.0
		for harmonic, amplitude := range amplitudes {
			number := float64(harmonic + 1)
			overtone := number * frequency * math.Sqrt(1+stretch*number*number)
			if amplitude == 0 || overtone > 20000 {
				continue
			}
			sum += amplitude * math.Exp(-at*(0.7+0.4*float64(harmonic))) * math.Sin(2*math.Pi*overtone*at+phases[harmonic])
		}
		samples[i] = float32(0.3 * sum * min(1, at/0.002))
	}
	return samples
}

func harmonics(count int, fundamental float64) []float64 {
	amplitudes := make([]float64, count)
	for i := range amplitudes {
		amplitudes[i] = 1 / float64(i+1)
	}
	amplitudes[0] = fundamental
	return amplitudes
}

// sine is a steady sine with a random phase.
func sine(frequency, seconds float64, seed int64) []float32 {
	phase := rand.New(rand.NewSource(seed)).Float64() * 2 * math.Pi
	samples := make([]float32, int(seconds*rate))
	for i := range samples {
		samples[i] = float32(0.3 * math.Sin(2*math.Pi*frequency*float64(i)/rate+phase))
	}
	return samples
}

// strum is a Karplus-Strong string tuned by an allpass, and the frequency it
// truly rings at, from the phase delay of its loop.
func strum(frequency, seconds float64, seed int64) ([]float32, float64) {
	random := rand.New(rand.NewSource(seed))
	period := rate / frequency
	count := int(period - 0.6)
	fraction := period - 0.5 - float64(count)
	coefficient := (1 - fraction) / (1 + fraction)
	line := make([]float64, count)
	for i := range line {
		line[i] = random.Float64()*2 - 1
	}
	samples := make([]float32, int(seconds*rate))
	gain := math.Pow(0.001, 1/(frequency*3))
	at, previous, input, output := 0, 0.0, 0.0, 0.0
	for i := range samples {
		value := line[at]
		average := gain * 0.5 * (value + previous)
		previous = value
		delayed := coefficient*average + input - coefficient*output
		input, output = average, delayed
		line[at] = delayed
		at = (at + 1) % count
		samples[i] = float32(0.5 * value)
	}
	angle := 2 * math.Pi * frequency / rate
	for range 50 {
		phase := math.Atan2(-math.Sin(angle), coefficient+math.Cos(angle)) - math.Atan2(-coefficient*math.Sin(angle), 1+coefficient*math.Cos(angle))
		angle = 2 * math.Pi / (float64(count) + 0.5 - phase/angle)
	}
	return samples, angle * rate / (2 * math.Pi)
}

func noisy(samples []float32, signalToNoise float64, seed int64) []float32 {
	random := rand.New(rand.NewSource(seed))
	energy := 0.0
	for _, v := range samples {
		energy += float64(v) * float64(v)
	}
	level := math.Sqrt(energy/float64(len(samples))) * math.Pow(10, -signalToNoise/20)
	output := make([]float32, len(samples))
	for i, v := range samples {
		output[i] = v + float32(random.NormFloat64()*level)
	}
	return output
}

type result struct {
	first     float64 // ms to the first note
	worst     float64 // largest error after 300 ms, in cents
	low, high float64 // of the cents shown after 300 ms
	octaves   int     // notes shown more than six semitones off
	notes     int     // readings with a note
	readings  []reading
}

// listen runs samples through an analyzer; truth gives the frequency at a time in
// seconds.
func listen(samples []float32, truth func(float64) float64, reference float64) result {
	analyzer := newAnalyzer(reference)
	result := result{first: -1, low: math.Inf(1), high: math.Inf(-1)}
	for i, v := range samples {
		if !analyzer.step(v) {
			continue
		}
		result.readings = append(result.readings, analyzer.now)
		if analyzer.now.note < 0 {
			continue
		}
		result.notes++
		milliseconds := float64(i+1) / rate * 1000
		if result.first < 0 {
			result.first = milliseconds
		}
		f := truth(milliseconds / 1000)
		distance := cents(analyzer.now.frequency, f)
		if math.Abs(distance) > 600 || analyzer.now.note != midi(f, reference) && math.Abs(cents(f, reference)-100*float64(midi(f, reference)-69)) < 40 {
			result.octaves++
		}
		if milliseconds > 300 {
			result.worst = max(result.worst, math.Abs(distance))
			result.low, result.high = min(result.low, analyzer.now.cents), max(result.high, analyzer.now.cents)
		}
	}
	return result
}

func steady(frequency float64) func(float64) float64 {
	return func(float64) float64 { return frequency }
}

// check fails unless the note is found within accuracy cents, with no octave
// error, and in time: 72 ms from 80 Hz up and 122 ms below. A note shows
// after two readings agree on it, one step of 10.7 ms after the first.
func check(t *testing.T, name string, frequency float64, result result, accuracy float64) {
	t.Helper()
	late := 72.0
	if frequency < 80 {
		late = 122
	}
	if result.first < 0 || result.first > late || result.worst > accuracy || result.octaves > 0 {
		t.Errorf("%s %.2f Hz: first %.1f ms, error %.3f cents, %d octave errors", name, frequency, result.first, result.worst, result.octaves)
	}
}

func TestSines(t *testing.T) {
	worst, steadiness := 0.0, 0.0
	for _, reference := range []float64{435, 440, 445} {
		for note := 21; note <= 88; note++ {
			f := reference * math.Pow(2, (float64(note-69)*100+[]float64{0, 17, -23, 41}[note%4])/1200)
			result := listen(sine(f, 0.6, int64(note)), steady(f), reference)
			check(t, "sine", f, result, 0.5)
			if result.notes > 0 && result.readings[len(result.readings)-1].note != note {
				t.Errorf("sine %.2f Hz at A4 = %v: note %d, not %d", f, reference, result.readings[len(result.readings)-1].note, note)
			}
			worst, steadiness = max(worst, result.worst), max(steadiness, result.high-result.low)
		}
	}
	t.Logf("sines A0 to E6: error up to %.3f cents, shown cents move %.3f", worst, steadiness)
}

// TestOffset plays notes over an offset of 0.1 that was there before them, as
// the converter's would be.
func TestOffset(t *testing.T) {
	for _, frequency := range []float64{27.5, 32.7, 41.2, 110, 1318.51} {
		samples := append(make([]float32, rate/4), sine(frequency, 0.6, 15)...)
		for i := range samples {
			samples[i] += 0.1
		}
		analyzer, worst := newAnalyzer(440), 0.0
		for i, v := range samples {
			if analyzer.step(v) && i > rate*55/100 {
				worst = max(worst, math.Abs(cents(analyzer.now.frequency, frequency)))
			}
		}
		if worst > 0.5 {
			t.Errorf("%.2f Hz over an offset: %.3f cents off", frequency, worst)
		}
	}
}

func TestPlucks(t *testing.T) {
	for _, f := range []float64{27.5, 30.87, 41.2, 55, 82.41, 110, 146.83, 196, 246.94, 329.63, 659.26, 987.77, 1318.51} {
		result := listen(tone(f, 1, harmonics(12, 1), 0, 1), steady(f), 440)
		check(t, "pluck", f, result, 0.5)
		t.Logf("pluck %7.2f Hz: first %5.1f ms, error %.3f cents", f, result.first, result.worst)
	}
}

func TestStrings(t *testing.T) {
	for _, f := range []float64{27.5, 30.87, 41.2, 46.25, 55, 61.74, 82.41, 110, 146.83, 196, 246.94, 329.63, 659.26, 1318.51} {
		samples, truth := strum(f, 1.5, 4)
		result := listen(samples, steady(truth), 440)
		check(t, "Karplus-Strong", truth, result, 0.5)
		t.Logf("Karplus-Strong %7.2f Hz: first %5.1f ms, error %.3f cents", f, result.first, result.worst)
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
			result := listen(tone(f, 1, harmonics(12, 1), stretch, 5), steady(f), 440)
			if result.first < 0 || result.worst > 25 || result.octaves > 0 || result.high-result.low > 10 {
				t.Errorf("stiff %.2f Hz, %v: first %.1f ms, off %.2f cents, moves %.2f, %d octave errors", f, stretch, result.first, result.worst, result.high-result.low, result.octaves)
			}
		}
	}
}

func TestNoise(t *testing.T) {
	for _, frequency := range []float64{41.2, 82.41, 329.63, 1318.51} {
		accuracy := 0.5
		if frequency < 80 {
			accuracy = 1
		}
		result := listen(noisy(tone(frequency, 1, harmonics(12, 1), 0, 6), 20, 7), steady(frequency), 440)
		check(t, "20 dB above the noise", frequency, result, accuracy)
		t.Logf("20 dB above the noise %7.2f Hz: error %.3f cents", frequency, result.worst)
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
	for name, samples := range map[string][]float32{"noise": white, "hum": hum, "silence": make([]float32, rate)} {
		if result := listen(samples, steady(1), 440); result.notes > 0 {
			t.Errorf("%s: %d notes", name, result.notes)
		}
	}
}

func TestBroken(t *testing.T) {
	samples := tone(110, 1.5, harmonics(12, 1), 0, 9)
	for i := 24000; i < 24064; i++ {
		samples[i] = float32(math.NaN())
	}
	for i := 36000; i < 36010; i++ {
		samples[i] = 1
	}
	result := listen(samples, steady(110), 440)
	check(t, "broken", 110, result, 0.5)
	for _, reading := range result.readings {
		if math.IsNaN(reading.frequency) || reading.note >= 0 && reading.note != 45 {
			t.Fatalf("broken input shown as %+v", reading)
		}
	}
}

func TestVibrato(t *testing.T) {
	const frequency = 196
	samples, phase := make([]float32, rate), 0.0
	for i := range samples {
		phase += 2 * math.Pi * frequency * math.Pow(2, 20*math.Sin(2*math.Pi*5.5*float64(i)/rate)/1200) / rate
		samples[i] = float32(0.3*math.Sin(phase) + 0.15*math.Sin(2*phase) + 0.1*math.Sin(3*phase))
	}
	analyzer, sum, count, low, high := newAnalyzer(440), 0.0, 0, math.Inf(1), math.Inf(-1)
	for i, v := range samples {
		if analyzer.step(v) && i > rate*3/10 {
			c := cents(analyzer.now.frequency, frequency)
			sum, count, low, high = sum+c, count+1, min(low, c), max(high, c)
		}
	}
	if math.Abs(sum/float64(count)) > 1 || high-low > 10 {
		t.Errorf("vibrato of 40 cents shown off by %.2f on average, moving %.2f", sum/float64(count), high-low)
	}
}

// TestChanges plays one note after another and times how soon the second is
// shown within a cent.
func TestChanges(t *testing.T) {
	for _, test := range []struct{ from, to, fundamental, within float64 }{{82.41, 110, 1, 60}, {41.2, 30.87, 0.1, 120}} {
		samples := append(tone(test.from, 0.5, harmonics(16, test.fundamental), 0, 10), tone(test.to, 0.8, harmonics(16, test.fundamental), 0, 11)...)
		analyzer, settled := newAnalyzer(440), -1.0
		for i, v := range samples {
			if !analyzer.step(v) || i < rate/2 {
				continue
			}
			if math.Abs(cents(analyzer.now.frequency, test.to)) < 1 {
				if settled < 0 {
					settled = float64(i-rate/2) / rate * 1000
				}
			} else {
				settled = -1
			}
		}
		if settled < 0 || settled > test.within {
			t.Errorf("%.2f to %.2f Hz: settled after %.1f ms", test.from, test.to, settled)
		}
		t.Logf("%.2f to %.2f Hz: settled after %.1f ms", test.from, test.to, settled)
	}
}

// TestGlide bends A2 up a semitone in a second: the note changes once.
func TestGlide(t *testing.T) {
	samples, phase := make([]float32, 3*rate/2), 0.0
	for i := range samples {
		bend := min(1, max(0, float64(i)/rate-0.25))
		phase += 2 * math.Pi * 110 * math.Pow(2, bend/12) / rate
		samples[i] = float32(0.3*math.Sin(phase) + 0.1*math.Sin(2*phase))
	}
	changes, last := 0, -1
	for _, reading := range listen(samples, steady(110), 440).readings {
		if reading.note >= 0 && reading.note != last {
			changes, last = changes+1, reading.note
		}
	}
	if changes != 2 || last != 46 {
		t.Errorf("a bend from 45 to 46 showed %d notes, the last %d", changes, last)
	}
}

func TestReferenceKeepsTheNote(t *testing.T) {
	analyzer := newAnalyzer(440)
	for _, v := range tone(110, 0.6, harmonics(12, 1), 0, 12) {
		analyzer.step(v)
	}
	before := analyzer.now
	analyzer.reference = 445
	analyzer.show()
	if d := before.cents - analyzer.now.cents - cents(445, 440); math.Abs(d) > 1e-9 || analyzer.now.frequency != before.frequency {
		t.Errorf("A4 = 445 moved the cents by %v more than it should", d)
	}
}

func set(t *testing.T, tuner *Tuner, settings *proto.TunerSettings) {
	t.Helper()
	if _, err := tuner.Set(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
}

// watch stands for a phone with the tuner open, until stop is called.
func watch(tuner *Tuner, seen func(*proto.TunerState)) (stop func()) {
	context, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = tuner.follow(context, func(state *proto.TunerState) error { seen(state); return nil })
	}()
	for !tuner.on.Load() {
		time.Sleep(time.Millisecond)
	}
	return func() { cancel(); <-done }
}

func TestSet(t *testing.T) {
	muted := []bool{}
	tuner := New(func(on bool) { muted = append(muted, on) })
	for _, reference := range []float32{414.9, 466.1, float32(math.NaN())} {
		if _, err := tuner.Set(context.Background(), &proto.TunerSettings{Reference: reference}); err == nil {
			t.Errorf("reference %v taken", reference)
		}
	}
	set(t, tuner, &proto.TunerSettings{Mute: true}) // not watched: nothing is muted
	stop := watch(tuner, func(*proto.TunerState) {})
	if settings := tuner.state.Get().Settings; settings.Reference != 440 || !settings.On || !settings.Mute {
		t.Errorf("settings %v", settings)
	}
	set(t, tuner, &proto.TunerSettings{On: false, Reference: 441})
	if !tuner.on.Load() {
		t.Error("Set turned the tuner off while it was watched")
	}
	set(t, tuner, &proto.TunerSettings{Reference: 441, Mute: true})
	stop() // the phone went: the sound comes back
	if settings := tuner.state.Get().Settings; settings.On {
		t.Errorf("settings %v after the phone went", settings)
	}
	if want := []bool{false, true, false, true, false}; !slices.Equal(muted, want) {
		t.Errorf("muted %v, want %v", muted, want)
	}
}

// The reference and the mute are there again after the power was off.
func TestStart(t *testing.T) {
	files := [2]*os.File{}
	for i := range files {
		files[i], _ = os.Create(filepath.Join(t.TempDir(), "database"))
	}
	database, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	tuner := New(func(bool) {})
	tuner.Start(database)
	set(t, tuner, &proto.TunerSettings{Reference: 432, Mute: true})
	tuner.later.Write()
	next := New(func(bool) {})
	next.Start(database)
	if settings := next.state.Get().Settings; settings.Reference != 432 || !settings.Mute || settings.On {
		t.Errorf("settings %v", settings)
	}
}

// TestTuner plays a note through Listen and watches what the phone is told.
func TestTuner(t *testing.T) {
	tuner := New(func(bool) {})
	var all []*proto.TunerState
	var mu sync.Mutex
	stop := watch(tuner, func(state *proto.TunerState) { mu.Lock(); all = append(all, state); mu.Unlock() })
	samples := tone(110, 1, harmonics(12, 1), 0, 13)
	for i := 0; i < len(samples); i += 64 {
		tuner.Listen(samples[i : i+64])
		if i%512 == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for tuner.state.Get().Note != 45 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	set(t, tuner, &proto.TunerSettings{Reference: 432})
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 8192; i += 64 {
		tuner.Listen(samples[i : i+64])
	}
	time.Sleep(100 * time.Millisecond)
	if now := tuner.state.Get(); now.Note != 45 || math.Abs(float64(now.Cents)-31.8) > 0.5 {
		t.Errorf("at a reference of 432 Hz it tells %v", now)
	}
	stop()
	all = append(all, tuner.state.Get())
	if len(all) < 3 || len(all) > 25 {
		t.Errorf("told the phone %d times in a second", len(all))
	}
	heard := false
	for _, state := range all {
		heard = heard || state.Note == 45 && math.Abs(float64(state.Cents)) < 0.5
	}
	if last := all[len(all)-1]; !heard || last.Note != -1 || last.Settings.On {
		t.Errorf("heard %v, last %v", heard, last)
	}
}

func TestListenAllocates(t *testing.T) {
	tuner := New(func(bool) {})
	defer watch(tuner, func(*proto.TunerState) {})()
	block := sine(110, 64.0/rate, 1)
	if n := testing.AllocsPerRun(1000, func() { tuner.Listen(block) }); n != 0 {
		t.Errorf("Listen allocates %v times", n)
	}
}

// BenchmarkAnalysis reports the share of one core that the analysis of a
// low bass note, the dearest, takes.
func BenchmarkAnalysis(b *testing.B) {
	for _, f := range []float64{30.87, 41.2, 329.63} {
		samples := tone(f, 1, harmonics(12, 1), 0, 14)
		b.Run(fmt.Sprint(f, " Hz"), func(b *testing.B) {
			analyzer := newAnalyzer(440)
			for b.Loop() {
				for _, v := range samples {
					analyzer.step(v)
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
		samples := tone(110, 1.5, harmonics(12, 1), 0, 9)
		for i := range samples {
			samples[i] = float32(max(-1, min(1, level*float64(samples[i]))))
		}
		var energy float64
		for _, v := range samples {
			energy += float64(v) * float64(v)
		}
		result := listen(samples, steady(110), 440)
		check(t, fmt.Sprintf("at %.0f dBFS", 10*math.Log10(energy/float64(len(samples)))), 110, result, 0.5)
	}
}

// A foot turns the tuner on without a phone, and nobody hears the guitar meanwhile,
// also if the player likes to hear it with the phone in the hand.
func TestHold(t *testing.T) {
	var muted bool
	tuner := New(func(on bool) { muted = on })
	is := func(on, mute bool, when string) {
		t.Helper()
		if tuner.on.Load() != on || muted != mute {
			t.Errorf("%s: on %v, muted %v", when, tuner.on.Load(), muted)
		}
	}
	tuner.Hold(true)
	is(true, true, "by foot")
	tuner.Hold(true)
	tuner.watching(1)
	tuner.Hold(false)
	is(true, false, "with a phone, after the foot")
	tuner.Hold(true)
	is(true, true, "with both")
	tuner.watching(-1)
	is(true, true, "the phone went away")
	tuner.Hold(false)
	is(false, false, "off")
}
