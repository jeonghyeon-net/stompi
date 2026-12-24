package circuit

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func through(buckets *Buckets, in, clock []float32, block int) []float32 {
	out := make([]float32, len(in))
	for at := 0; at < len(in); at += block {
		end := min(at+block, len(in))
		buckets.Roll(clock[at:end])
		buckets.Record(append([]float32(nil), in[at:end]...))
		buckets.Play(out[at:end])
	}
	return out
}

// The chips' harmonics were worked out bucket by bucket at 32 times the rate, from curves that
// agree with the makers' data sheets.
func TestBucketsBendAsTheChips(t *testing.T) {
	for _, row := range []struct {
		name                       string
		chip                       Chip
		volts, gain, second, third float64
	}{
		{"1024 at 15 volts", Buckets1024, 0.1, 0.38, 0.0248, 0.0018},
		{"1024 at 15 volts", Buckets1024, 1, 0.33, 0.2495, 0.1774},
		{"1024 at 15 volts", Buckets1024, 2, 0.19, 0.5072, 0.7213},
		{"1024 at 15 volts", Buckets1024, 3, -0.69, 0.6237, 7.363},
		{"1024 at 15 volts", Buckets1024, 4, -2.61, 0.5064, 17.3},
		{"4096", Buckets4096, 0.1, 0.97, 0.0248, 0.0007},
		{"4096", Buckets4096, 1, 0.95, 0.2482, 0.0733},
		{"4096", Buckets4096, 3, 0, 0.589, 7.54},
		{"1024 at 5 volts", Buckets5V, 0.05, 1.98, 0.0495, 0.0037},
		{"1024 at 5 volts", Buckets5V, 0.4, 1.92, 0.3992, 0.2359},
		{"1024 at 5 volts", Buckets5V, 0.6, 1.84, 0.6042, 0.5356},
		{"1024 at 5 volts", Buckets5V, 1.2, -1.38, 0.5252, 18.93},
	} {
		out := through(NewBuckets(row.chip, 20e3, 40e3), tone(14400, 1000, row.volts), steady(14400, 40e3), 32)[9600:]
		level := spun(out, 1000)
		if apart := decibels(level/row.volts) - row.gain; math.Abs(apart) > 0.05 {
			t.Errorf("%s, %.2f V: %.2f dB apart", row.name, row.volts, apart)
		}
		for i, percent := range []float64{row.second, row.third} {
			if apart := decibels(100 * spun(out, 1000*float64(i+2)) / level / percent); percent > 0.02 && math.Abs(apart) > 0.5 {
				t.Errorf("%s, %.2f V: harmonic %d is %.2f dB apart", row.name, row.volts, i+2, apart)
			}
		}
	}
}

// A loud wave above the clipping makes harmonics that would fold back at 48 kHz.
func TestBucketsFoldLittleBack(t *testing.T) {
	out := through(NewBuckets(Buckets1024, 20e3, 95e3), tone(14400, 5000, 4), steady(14400, 95e3), 32)[4800:]
	for _, hertz := range []float64{3000, 7000, 13000} { // of the 9th, 11th and 7th harmonic
		if level := decibels(spun(out, hertz) / spun(out, 5000)); level > -60 {
			t.Errorf("%.1f dB at %.0f Hz", level, hertz)
		}
	}
}

func TestCompanderKeepsItsLaw(t *testing.T) {
	// The data sheet of the chip, in decibels against 0.775 volts, and what its bias current adds.
	for _, row := range [][3]float64{{-60, -30, -115.4}, {-40, -20, -79.4}, {-20, -10, -40}, {0, 0, 0}, {6, 3, 12}} {
		for half, want := range row[1:] {
			samples := tone(48000, 1000, 0.775*math.Sqrt2*math.Pow(10, row[0]/20))
			compander := NewCompander(0.6978, 7, 0.02) // the mean of a wave of 0.775 volts
			if half == 0 {
				compander.Compress(samples)
			} else {
				compander.Expand(samples)
			}
			got := decibels(spun(samples[38400:], 1000) / (0.775 * math.Sqrt2))
			if math.Abs(got-want) > 0.2 {
				t.Errorf("%.0f dB become %.2f, not %.2f", row[0], got, want)
			}
		}
	}
}

func TestCompanderGivesBackWhatItTook(t *testing.T) {
	in := tone(24000, 220, 0.5)
	for i := range in {
		in[i] *= float32(math.Exp(-float64(i) / 6000))
	}
	out := append([]float32(nil), in...)
	first, second := NewCompander(0.7, 7, 0.0068), NewCompander(0.7, 7, 0.0068)
	first.Compress(out)
	second.Expand(out)
	if apart := less(out[480:], in[480:]); apart > -60 {
		t.Errorf("error of %.1f dB", apart)
	}
}

func less(a, b []float32) float64 {
	var apart, size float64
	for i := range a {
		way := float64(a[i]) - float64(b[i])
		apart += way * way
		size += float64(b[i]) * float64(b[i])
	}
	return 10 * math.Log10(apart/size+1e-30)
}

// everything makes each part anew and sends a sound through all of them in blocks.
func everything(in []float32, block int) map[string][]float32 {
	clock, speed := make([]float32, len(in)), make([]float32, len(in))
	for i := range clock {
		turn := math.Sin(2 * math.Pi * 3 * float64(i) / signal.Rate)
		clock[i], speed[i] = float32(50e3*math.Exp2(turn)), float32(0.19*(1+0.02*turn))
	}
	all := map[string][]float32{"buckets": through(NewBuckets(Buckets1024, 5e3, clock[0]), in, clock, block)}
	compress, expand := NewCompander(0.7, 7, 0.01), NewCompander(0.7, 7, 0.01)
	tape, drift := NewTape(Machine{Full: 0.5, Noise: 1e-4}, 0.05, 0.19, 0.01, 0.02), NewDrift(Reel, 5e-4, 1)
	made := [3][]float32{append([]float32(nil), in...), append([]float32(nil), in...), make([]float32, len(in))}
	for at := 0; at < len(in); at += block {
		end := min(at+block, len(in))
		compress.Compress(made[0][at:end])
		expand.Expand(made[1][at:end])
		drift.Process(speed[at:end], 1, 1)
		tape.Roll(speed[at:end])
		tape.Record(append([]float32(nil), in[at:end]...))
		tape.Play(made[2][at:end], 1, 0)
	}
	all["compressor"], all["expander"], all["tape"] = made[0], made[1], made[2]
	return all
}

func TestBlocksDoNotCount(t *testing.T) {
	in := tone(24000, 700, 0.6)
	want := everything(in, 32)
	for _, block := range []int{1, 16, 256} {
		for name, got := range everything(in, block) {
			if apart := less(got[9600:], want[name][9600:]); apart > -80 {
				t.Errorf("%s in blocks of %d: %.1f dB apart", name, block, apart)
			}
		}
	}
}

func TestPartsForgetWhatIsNoNumber(t *testing.T) {
	in := tone(24000, 700, 0.6)
	want := everything(in, 32)
	copy(in[100:], []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), 1e30})
	for name, got := range everything(in, 32) {
		if apart := less(got[14400:], want[name][14400:]); !(apart < -80) {
			t.Errorf("%s: %.1f dB apart a third of a second later", name, apart)
		}
	}
}

func TestPartsTakeNoMemory(t *testing.T) {
	block, clock, speed := tone(32, 1500, 0.6), steady(32, 50e3), steady(32, 0.19)
	buckets, tape, drift := NewBuckets(Buckets1024, 5e3, 50e3), NewTape(Machine{Full: 0.5, Noise: 1e-4}, 0.05, 0.19, 0.01), NewDrift(Reel, 5e-4, 1)
	compander := NewCompander(0.7, 7, 0.01)
	if count := testing.AllocsPerRun(100, func() {
		drift.Process(speed, 1, 1)
		tape.Roll(speed)
		tape.Play(block, 0, 1e-6)
		tape.Record(block)
		buckets.Roll(clock)
		buckets.Play(block)
		buckets.Record(block)
		compander.Compress(block)
		compander.Expand(block)
	}); count > 0 {
		t.Errorf("%v pieces of memory a block", count)
	}
}

// Below its slowest clock a chip sounds as a longer one does.
func TestBucketsGrowLonger(t *testing.T) {
	grown, long := Buckets1024, Buckets1024
	grown.Slowest, long.Stages = 8000, 4096
	in := tone(28800, 1500, 1)
	out, want := through(NewBuckets(grown, 1000, 2000), in, steady(28800, 2000), 32), through(NewBuckets(long, 4000, 8000), in, steady(28800, 8000), 32)
	apart, all := 0.0, 0.0
	for i := 19200; i < len(out); i++ {
		apart += float64((out[i] - want[i]) * (out[i] - want[i]))
		all += float64(want[i] * want[i])
	}
	if level := 0.5 * decibels(apart/all); level > -60 {
		t.Errorf("%.1f dB apart", level)
	}
}

func BenchmarkBuckets(b *testing.B) {
	in := make([]float32, 32)
	for i := range in {
		in[i] = float32(math.Sin(2 * math.Pi * float64(i) / 32))
	}
	for name, hertz := range map[string]float32{"slow": 12e3, "fast": 100e3} {
		b.Run(name, func(b *testing.B) {
			clock, block := make([]float32, 32), make([]float32, 32)
			for i := range clock {
				clock[i] = hertz
			}
			buckets := NewBuckets(Buckets1024, 1000, hertz)
			for range b.N {
				buckets.Roll(clock)
				buckets.Play(block)
				copy(block, in)
				buckets.Record(block)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
		})
	}
	b.Run("tape", func(b *testing.B) {
		block, speed := make([]float32, 32), make([]float32, 32)
		tape, drift := NewTape(Machine{Full: 0.5}, 0.05, 0.19, 0.03), NewDrift(Reel, 5e-4, 1)
		for range b.N {
			for i := range speed {
				speed[i] = 0.19
			}
			drift.Process(speed, 1, 1)
			tape.Roll(speed)
			tape.Play(block, 0, 0)
			copy(block, in)
			tape.Record(block)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
	})
	b.Run("compander", func(b *testing.B) {
		block := make([]float32, 32)
		first, second := NewCompander(0.7, 7, 0.01), NewCompander(0.7, 7, 0.01)
		for range b.N {
			copy(block, in)
			first.Compress(block)
			second.Expand(block)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
	})
}
