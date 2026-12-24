package effect

import (
	"encoding/binary"
	"flag"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Every kind of block goes through these tests: whatever its knobs, it must
// not make numbers that are not, blow up, ring on for ever, or take too long.

var render = flag.String("render", "", "a folder to write what each kind of block makes of a guitar into, as WAV")

// guitar plucks strings, as a guitar does, by Karplus and Strong: a burst of
// noise in a loop as long as the note, which a low pass makes fade.
func guitar(seconds float64, notes ...float64) []float32 {
	out := make([]float32, int(seconds*Rate))
	random := rand.New(rand.NewPCG(1, 2))
	each := len(out) / len(notes)
	for n, frequency := range notes {
		loop := make([]float32, int(Rate/frequency))
		for i := range loop {
			loop[i] = 0.5 * (random.Float32()*2 - 1)
		}
		for i := range each {
			j := i % len(loop)
			v := loop[j]
			loop[j] = 0.996 * 0.5 * (v + loop[(j+1)%len(loop)])
			out[n*each+i] += 0.6 * v
		}
	}
	return out
}

// play sends a sound through a block in blocks of Frames; turn may
// change the knobs before each.
func play(block Block, kind *Kind, in []float32, turn func(frame int, knobs []float32)) []float32 {
	out := unguarded(block, kind, in, turn)
	numbers(out)
	return out
}

// unguarded is play for what may be no number.
func unguarded(block Block, kind *Kind, in []float32, turn func(frame int, knobs []float32)) []float32 {
	out := make([]float32, len(in))
	copy(out, in)
	knobs := kind.Defaults()
	var context Context
	context.Tempo = 120
	for n := 0; n+Frames <= len(out); n += Frames {
		if turn != nil {
			turn(n, knobs)
		}
		block.Process(out[n:n+Frames], knobs, &context)
	}
	return out
}

func peak(samples []float32) (most float64) {
	for _, v := range samples {
		if v != v || math.IsInf(float64(v), 0) {
			return math.Inf(1)
		}
		most = max(most, math.Abs(float64(v)))
	}
	return most
}

// number stops a test that measures what is no number: every comparison with
// NaN is false, so that it would pass, and infinity passes where more is better.
func number(v float64) float64 {
	if v != v {
		panic("a block plays what is no number")
	}
	return v
}

// numbers does so for all that a block plays.
func numbers(sides ...[]float32) {
	for _, side := range sides {
		if math.IsInf(peak(side), 0) {
			number(math.NaN())
		}
	}
}

// Whatever its knobs, and after noise as loud as another block may send, a kind
// plays numbers.
func TestEveryKindPlaysNumbers(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	in := guitar(0.4, 82.4, 329.6)
	for i := range in[:Rate/10] {
		in[i] = 32*random.Float32() - 16
	}
	for _, kind := range Kinds() {
		t.Run(kind.Name, func(t *testing.T) {
			try := func(values map[string]float32) {
				if p := peak(unguarded(kind.New(), kind, in, with(kind, values))); math.IsInf(p, 0) {
					t.Errorf("plays what is no number, with %v", values)
				}
			}
			try(nil)
			for _, parameter := range kind.Parameters {
				try(map[string]float32{parameter.Name: parameter.Min})
				try(map[string]float32{parameter.Name: parameter.Max})
			}
		})
	}
}

// tail is how long a block may ring once the sound stops: a delay with its
// longest time and most feedback, or a long reverb.
const tail = 30 * Rate

func TestKinds(t *testing.T) {
	for _, kind := range Kinds() {
		t.Run(kind.Name, func(t *testing.T) {
			if kind.About == "" {
				t.Error("does not say what it does")
			}
			for _, parameter := range kind.Parameters {
				if parameter.Default < parameter.Min || parameter.Default > parameter.Max {
					t.Errorf("%s starts at %v, out of its reach", parameter.Name, parameter.Default)
				}
			}
			if kind.Files != "" {
				t.Skip("plays a file: its own tests load one")
			}
			in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
			out := play(kind.New(), kind, in, nil)
			if p := peak(out); p > 8 {
				t.Errorf("with its defaults it reaches %.2f", p)
			}
			if *render != "" {
				wav(t, filepath.Join(*render, kind.Name+".wav"), out)
			}

			// every knob at its least and at its most, at once and alone
			for _, at := range []func(Parameter) float32{
				func(parameter Parameter) float32 { return parameter.Min },
				func(parameter Parameter) float32 { return parameter.Max },
			} {
				turn := func(_ int, knobs []float32) {
					for i, parameter := range kind.Parameters {
						knobs[i] = at(parameter)
					}
				}
				if p := peak(play(kind.New(), kind, in, turn)); p > 16 {
					t.Errorf("with every knob at an end it reaches %.2f", p)
				}
			}

			// knobs turned anywhere, every 20 ms
			random := rand.New(rand.NewPCG(3, 4))
			turn := func(frame int, knobs []float32) {
				if frame%(Rate/50) < Frames {
					for i, parameter := range kind.Parameters {
						knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
					}
				}
			}
			if p := peak(play(kind.New(), kind, in, turn)); p > 16 {
				t.Errorf("with knobs turned at random it reaches %.2f", p)
			}

			// the sound stops: nothing may ring on for ever, whatever the knobs
			block := kind.New()
			sound := append(guitar(1, 110), make([]float32, tail)...)
			out = play(block, kind, sound, func(_ int, knobs []float32) {
				for i, parameter := range kind.Parameters {
					if parameter.Name == "feedback" || parameter.Name == "decay" || parameter.Name == "time" {
						knobs[i] = parameter.Max
					}
				}
			})
			if p := peak(out[len(out)-Rate:]); p > 1e-5 {
				t.Errorf("%.0f s after the sound stopped it still makes %.1f dB", float64(tail)/Rate, 20*math.Log10(p))
			}
		})
	}
}

// BenchmarkKinds measures the time a block takes, against 667 µs: the mean, and
// the most that any block of the test sound takes, with the knobs at rest and
// with all of them turning. Each pass plays the same, so the least time of a
// block over some 8 passes is its own and not the machine's.
func BenchmarkKinds(b *testing.B) {
	for _, kind := range Kinds() {
		if kind.Files != "" {
			continue
		}
		b.Run(kind.Name, func(b *testing.B) {
			still, turned := make([]time.Duration, len(testSound)/Frames), make([]time.Duration, len(testSound)/Frames)
			for range b.N {
				timeBlocks(kind, still, false)
				timeBlocks(kind, turned, true)
			}
			var sum time.Duration
			for _, block := range still {
				sum += block
			}
			const whole = float64(time.Second) * Frames / Rate / 100
			b.ReportMetric(0, "ns/op")
			b.ReportMetric(float64(sum)/float64(len(still))/whole, "%mean")
			b.ReportMetric(float64(slices.Max(still))/whole, "%most")
			b.ReportMetric(float64(slices.Max(turned))/whole, "%turned")
		})
	}
}

// timeBlocks plays the test sound through a new block and keeps the least time of
// each block of frames in took.
func timeBlocks(kind *Kind, took []time.Duration, turn bool) {
	block, knobs, samples := kind.New(), kind.Defaults(), make([]float32, Frames)
	context := Context{Tempo: 120}
	signal.FlushDenormals() // as the pedal does
	block.Process(samples, knobs, &context)
	for n := range took {
		copy(samples, testSound[n*Frames:])
		if turn {
			for i, parameter := range kind.Parameters {
				if parameter.Choices == nil {
					knobs[i] = parameter.Min + (parameter.Max-parameter.Min)*(0.5+0.5*signal.Sine(float32(n)/1500+float32(i)/7))
				}
			}
		}
		start := time.Now()
		block.Process(samples, knobs, &context)
		if now := time.Since(start); took[n] == 0 || now < took[n] {
			took[n] = now
		}
	}
}

// wav writes 32-bit float mono at the rate.
func wav(t *testing.T, name string, samples []float32) {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	data = binary.LittleEndian.AppendUint32(data, 16)
	for _, v := range []uint16{3, 1} {
		data = binary.LittleEndian.AppendUint16(data, v)
	}
	data = binary.LittleEndian.AppendUint32(data, Rate)
	data = binary.LittleEndian.AppendUint32(data, Rate*4)
	data = binary.LittleEndian.AppendUint16(data, 4)
	data = binary.LittleEndian.AppendUint16(data, 32)
	data = append(data, "data"...)
	data = binary.LittleEndian.AppendUint32(data, uint32(4*len(samples)))
	for _, v := range samples {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
	}
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
