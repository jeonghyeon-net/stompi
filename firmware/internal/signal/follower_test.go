package signal

import (
	"math"
	"math/rand/v2"
	"testing"
)

// pluck adds a string to a sound: partials a little sharp the higher they are, which fall
// the sooner the higher, and the hiss of the pick. ratio moves the partials only.
func pluck(samples []float32, at int, frequency, level, ratio float64) {
	generator := rand.New(rand.NewPCG(1, uint64(at)))
	for k := 1.0; k*frequency < 7000; k++ {
		partial := k * frequency * math.Sqrt(1+0.00005*k*k)
		if partial*ratio > 20000 {
			break
		}
		size := level / k * math.Abs(math.Sin(math.Pi*k*0.18))
		for i := range samples[at:] {
			t := float64(i) / Rate
			samples[at+i] += float32(size * math.Exp(-(0.7+0.25*k)*t) * min(t/0.001, 1) * math.Sin(2*math.Pi*partial*ratio*t+1.3*k*k))
		}
	}
	for i := range min(240, len(samples)-at) {
		samples[at+i] += float32(0.1 * level * generator.NormFloat64() * math.Exp(-float64(i)/60))
	}
}

func centsBetween(one, other float32) float64 { return 1200 * math.Log2(float64(one/other)) }

func TestFollower(t *testing.T) {
	notes := []float64{41.2, 164.81, 440, 30.87, 196, 1318.5, 55, 523.25, 82.41, 659.26, 98, 987.77, 110, 1174.7, 146.83, 329.63, 73.42, 246.94}
	const length = Rate / 2
	samples := make([]float32, length*len(notes))
	for i, frequency := range notes {
		pluck(samples[:length*(i+1)], length*i, frequency, 0.3, 1)
	}
	follower := NewFollower()
	for i, frequency := range notes {
		known, period := 0.0, 1000/frequency
		allowed, late := 5.0, 10.0
		if frequency < 60 {
			late = 35
			allowed = 12 // the stretched partials of a stiff low string sound that much sharp at first
		}
		for j := 0; j < length; j += 8 {
			hertz, sure := follower.Process(samples[length*i+j:][:8])
			off := centsBetween(hertz, float32(frequency))
			since := float64(j+8) * 1000 / Rate
			switch {
			case known == 0 && sure > 0 && math.Abs(off) < 50:
				known = since
			case known > 0 && (sure == 0 || math.Abs(off) > 50) || since > period+40 && math.Abs(off) > allowed:
				t.Fatalf("%.1f Hz: %.1f cents off, sure %.2f, after %.1f ms", frequency, off, sure, since)
			}
		}
		if t.Logf("%7.1f Hz: known %.1f ms after its first period", frequency, known-period); known == 0 || known > period+late {
			t.Errorf("%.1f Hz: known after %.1f ms", frequency, known)
		}
	}
}

func TestFollowerIsSilent(t *testing.T) {
	generator := rand.New(rand.NewPCG(1, 2))
	follower := NewFollower()
	samples := make([]float32, 3*Rate)
	pluck(samples[:Rate], 0, 110, 0.3, 1)
	for i := range samples {
		samples[i] += 0.0003 * float32(generator.NormFloat64())
	}
	for i := 0; i < len(samples); i += 16 {
		if hertz, sure := follower.Process(samples[i : i+16]); i > 2*Rate && sure > 0 {
			t.Fatalf("it hears %.1f Hz in noise", hertz)
		}
	}
}

// Of two strings it hears the one picked last, though the other still rings.
func TestFollowerHearsTheLastNote(t *testing.T) {
	for _, notes := range [][2]float64{{110, 164.81}, {196, 146.83}, {82.41, 246.94}, {329.63, 220}} {
		samples := make([]float32, Rate)
		pluck(samples, 0, notes[0], 0.05, 1)
		pluck(samples, Rate/2, notes[1], 0.3, 1)
		follower := NewFollower()
		for i := 0; i < len(samples); i += 8 {
			hertz, _ := follower.Process(samples[i : i+8])
			if off := centsBetween(hertz, float32(notes[1])); i > Rate*53/100 && math.Abs(off) > 30 {
				t.Errorf("%.0f Hz over %.0f: %.0f Hz after %d ms", notes[1], notes[0], hertz, i*1000/Rate-500)
				break
			}
		}
	}
}

func TestFollowerBends(t *testing.T) {
	follower, phase := NewFollower(), 0.0
	var samples [16]float32
	for i := range 2 * Rate / 16 {
		now := 196 * math.Exp2((1-math.Cos(2*math.Pi*2*float64(i)*16/Rate))/12)
		for j := range samples {
			phase += now / Rate
			samples[j] = 0
			for k := 1.0; k < 9; k++ {
				samples[j] += float32(0.1 / k * math.Sin(2*math.Pi*k*phase+k*k))
			}
		}
		if hertz, _ := follower.Process(samples[:]); i > Rate/16/20 && math.Abs(centsBetween(hertz, float32(now))) > 25 {
			t.Fatalf("%.1f Hz, not %.1f", hertz, now)
		}
	}
}

func TestFollowerKeepsNoFault(t *testing.T) {
	samples := make([]float32, Rate/2)
	pluck(samples, 0, 220, 0.3, 1)
	one, other := NewFollower(), NewFollower()
	one.Process([]float32{float32(math.NaN()), float32(math.Inf(1)), 1e30})
	var hertz, sure, same float32
	for i := 0; i < len(samples); i += 32 {
		hertz, sure = one.Process(samples[i : i+32])
		other.Process(samples[i : i+16])
		same, _ = other.Process(samples[i+16 : i+32])
	}
	if sure == 0 || math.Abs(centsBetween(hertz, same)) > 0.01 {
		t.Errorf("%.3f Hz, sure %.2f, after a fault, %.3f without", hertz, sure, same)
	}
}

func BenchmarkFollower(b *testing.B) {
	samples := make([]float32, Rate)
	pluck(samples, 0, 82.41, 0.3, 1)
	follower, i := NewFollower(), 0
	for b.Loop() {
		follower.Process(samples[i : i+16])
		i = (i + 16) % len(samples)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/16, "ns/frame")
}
