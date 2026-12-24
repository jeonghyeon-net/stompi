package signal

import (
	"math"
	"math/cmplx"
	"testing"
)

// clean is the law for a voice in which no splice should be heard.
func clean(chords bool) Splice {
	return Splice{Near: 3, Far: Rate / 20, Least: Rate / 500, Most: Rate / 20, Fade: Rate / 80, Fresh: true, Chords: chords}
}

func shifted(splice Splice, in []float32, ratio float32, block int) []float32 {
	shifter, out, ratios := NewShifter(splice), make([]float32, len(in)), make([]float32, block)
	for i := range ratios {
		ratios[i] = ratio
	}
	for i := 0; i < len(in); i += block {
		end := min(i+block, len(in))
		shifter.Process(out[i:end], in[i:end], ratios[:end-i])
	}
	return out
}

// partial returns how loud and at what phase a wave is in a stretch of a sound.
func partial(samples []float32, frequency float64) complex128 {
	var sum complex128
	for i, sample := range samples {
		window := 1 - math.Cos(2*math.Pi*float64(i)/float64(len(samples)))
		sum += complex(float64(sample)*window, 0) * cmplx.Rect(2/float64(len(samples)), -2*math.Pi*frequency*float64(i)/Rate)
	}
	return sum
}

// Each partial of a note and of a chord comes out at its new pitch and as loud as it was.
func TestShifterMovesEveryPartial(t *testing.T) {
	for _, notes := range [][]float64{{82.41}, {440}, {41.2}, {110, 164.81, 220, 277.18, 329.63}} {
		in := make([]float32, 2*Rate)
		for _, frequency := range notes {
			pluck(in, 0, frequency, 0.1, 1)
		}
		for _, ratio := range []float64{0.5, 0.749, 1.0595, 1.498, 2} {
			out := shifted(clean(true), in, float32(ratio), 16)
			for _, frequency := range notes {
				for k := 1.0; k < 4; k++ {
					played := k * frequency * math.Sqrt(1+0.00005*k*k)
					if played*ratio < 50 || meets(played, frequency, notes) {
						continue
					}
					const length, later = Rate / 2, Rate / 5
					before, after := partial(in[Rate/2:][:length], played), partial(out[Rate/2:][:length], played*ratio)
					level := 20 * math.Log10(cmplx.Abs(after)/cmplx.Abs(before))
					after /= partial(out[Rate/2+later:][:length], played*ratio)
					turn := math.Remainder(-cmplx.Phase(after)-2*math.Pi*played*ratio*later/Rate, 2*math.Pi)
					cents := 1200 * math.Log2(1+turn*Rate/later/(2*math.Pi*played*ratio))
					if math.Abs(level) > 1 || math.Abs(cents) > 0.5 {
						t.Errorf("%.0f Hz of %.0f at %.3f: %.1f dB, %.2f cents", played, notes, ratio, level, cents)
					}
				}
			}
		}
	}
}

// meets tells whether a partial of another string is so near that the two beat.
func meets(partial, own float64, notes []float64) bool {
	for _, frequency := range notes {
		if frequency != own && math.Abs(math.Remainder(partial, frequency)) < 10 {
			return true
		}
	}
	return false
}

// A pick is heard within 6 ms, even during a splice of the note before.
func TestShifterIsAtThePickAtOnce(t *testing.T) {
	in := make([]float32, Rate)
	pluck(in, 0, 82.41, 0.05, 1)
	const at = Rate/2 + 77
	pluck(in, at, 146.83, 0.3, 1)
	for _, ratio := range []float32{0.5, 0.749, 1.0595, 1.498, 2} {
		late := heard(shifted(clean(true), in, ratio, 16)[at:]) - heard(in[at:])
		if t.Logf("%.3f: %.1f ms", ratio, late); late > 6 {
			t.Errorf("at %.3f the pick comes after %.1f ms", ratio, late)
		}
	}
}

// heard returns the milliseconds to where a sound first is loud.
func heard(samples []float32) float64 {
	for i, sample := range samples {
		if sample > 0.1 || sample < -0.1 {
			return float64(i) * 1000 / Rate
		}
	}
	return math.Inf(1)
}

// Without a search a law has its own beat, whatever is played: that of the first
// harmonizer, two readers 512 samples of 33.488 kHz apart, comes ratio less one times
// 32.7 times a second.
func TestShifterBeats(t *testing.T) {
	const apart = Rate * 512 / 33488.0
	in := make([]float32, 4*Rate)
	for i := range in {
		in[i] = 0.3 * float32(math.Sin(2*math.Pi*110*float64(i)/Rate))
	}
	for _, ratio := range []float64{0.8909, 1.0595, 1.4983} {
		splice := Splice{Near: apart / float32(ratio), Far: 3 * apart, Jumps: []float32{apart, apart}, Fade: apart / float32(ratio), Steps: 64}
		if ratio < 1 {
			splice.Jumps = []float32{-3 * apart, apart}
		}
		out := shifted(splice, in, float32(ratio), 16)
		beat := math.Abs(ratio-1) * 33488 / 1024
		level := func(at float64) float64 { return cmplx.Abs(partial(out[Rate+int(at):][:960], 110*ratio)) }
		least, most, off := math.Inf(1), 0.0, 0.0
		for at := 0.0; at < Rate; at += 100 {
			now := level(at)
			least, most = min(least, now), max(most, now)
			off = max(off, math.Abs(now-level(at+Rate/beat)))
		}
		dip := 20 * math.Log10(least/most)
		if t.Logf("%.4f: %.1f dB, repeats to %.3f", ratio, dip, off/most); dip > -4 || dip < -10 || off > 0.03*most {
			t.Errorf("at %.4f no beat of %.2f Hz", ratio, beat)
		}
	}
}

// At a ratio below 0 it plays pieces backwards.
func TestShifterPlaysBackwards(t *testing.T) {
	const piece = Rate / 5
	in := make([]float32, 3*piece)
	in[piece-1000] = 1
	out := shifted(Splice{Near: 100, Far: 100 + 2*piece, Jumps: []float32{-2 * piece}, Fade: 480}, in, -1, 16)
	// after the first piece it is where it began and meets the click on its way back
	loud := loudest(out[piece:])
	if want := (1000 - 100) / 2 * 1; loud < want-10 || loud > want+10+480 {
		t.Errorf("the click comes %d frames after the start of the piece, not %d", loud, want)
	}
}

func TestShifterIsTheSameInAnyBlock(t *testing.T) {
	in := make([]float32, Rate)
	pluck(in, 0, 110, 0.1, 1)
	pluck(in, Rate/2, 146.83, 0.2, 1)
	in[1000] = float32(math.NaN())
	for _, chords := range []bool{false, true} {
		one, other := shifted(clean(chords), in, 1.498, 16), shifted(clean(chords), in, 1.498, 37)
		for i := range one {
			if one[i] != other[i] {
				t.Fatalf("frame %d: %g in blocks of 16, %g in blocks of 37", i, one[i], other[i])
			}
		}
	}
}

func BenchmarkShifter(b *testing.B) {
	in := make([]float32, Rate)
	for _, frequency := range []float64{110, 164.81, 220, 277.18, 329.63} {
		pluck(in, 0, frequency, 0.1, 1)
	}
	for name, chords := range map[string]bool{"reader": false, "chords": true} {
		b.Run(name, func(b *testing.B) {
			shifter, i := NewShifter(clean(chords)), 0
			var out, ratio [16]float32
			for j := range ratio {
				ratio[j] = 1.498
			}
			for b.Loop() {
				shifter.Process(out[:], in[i:i+16], ratio[:])
				i = (i + 16) % len(in)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/16, "ns/frame")
		})
	}
}
