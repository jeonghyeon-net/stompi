package effect

import (
	"encoding/binary"
	"flag"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Every kind of block goes through these tests: whatever its knobs, it must
// not make numbers that are not, blow up, ring on for ever, or take too long.

var render = flag.String("render", "", "a folder to write what each kind of block makes of a guitar into, as WAV")

// guitar plucks strings, as a guitar does, by Karplus and Strong: a burst of
// noise in a loop as long as the note, which a low pass makes fade.
func guitar(seconds float64, notes ...float64) []float32 {
	out := make([]float32, int(seconds*Rate))
	r := rand.New(rand.NewPCG(1, 2))
	each := len(out) / len(notes)
	for n, hz := range notes {
		loop := make([]float32, int(Rate/hz))
		for i := range loop {
			loop[i] = 0.5 * (r.Float32()*2 - 1)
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
func play(b Block, k *Kind, in []float32, turn func(n int, p []float32)) []float32 {
	out := make([]float32, len(in))
	copy(out, in)
	p := k.Defaults()
	var ctx Context
	ctx.Tempo = 120
	for n := 0; n+Frames <= len(out); n += Frames {
		if turn != nil {
			turn(n, p)
		}
		b.Process(out[n:n+Frames], p, &ctx)
	}
	return out
}

func peak(x []float32) (most float64) {
	for _, v := range x {
		if v != v || math.IsInf(float64(v), 0) {
			return math.Inf(1)
		}
		most = max(most, math.Abs(float64(v)))
	}
	return most
}

// tail is how long a block may ring once the sound stops: a delay with its
// longest time and most feedback, or a long reverb.
const tail = 30 * Rate

func TestKinds(t *testing.T) {
	for _, k := range Kinds() {
		t.Run(k.Name, func(t *testing.T) {
			if k.About == "" {
				t.Error("does not say what it does")
			}
			if k.Files != "" {
				t.Skip("plays a file: its own tests load one")
			}
			in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
			out := play(k.New(), k, in, nil)
			if p := peak(out); p > 8 {
				t.Errorf("with its defaults it reaches %.2f", p)
			}
			if *render != "" {
				wav(t, filepath.Join(*render, k.Name+".wav"), out)
			}

			// every knob at its least and at its most, at once and alone
			for _, at := range []func(Param) float32{
				func(p Param) float32 { return p.Min },
				func(p Param) float32 { return p.Max },
			} {
				turn := func(_ int, p []float32) {
					for i, param := range k.Params {
						p[i] = at(param)
					}
				}
				if p := peak(play(k.New(), k, in, turn)); p > 16 {
					t.Errorf("with every knob at an end it reaches %.2f", p)
				}
			}

			// knobs turned anywhere, every 20 ms
			r := rand.New(rand.NewPCG(3, 4))
			turn := func(n int, p []float32) {
				if n%(Rate/50) < Frames {
					for i, param := range k.Params {
						p[i] = param.Min + r.Float32()*(param.Max-param.Min)
					}
				}
			}
			if p := peak(play(k.New(), k, in, turn)); p > 16 {
				t.Errorf("with knobs turned at random it reaches %.2f", p)
			}

			// the sound stops: nothing may ring on for ever, whatever the knobs
			b := k.New()
			sound := append(guitar(1, 110), make([]float32, tail)...)
			out = play(b, k, sound, func(_ int, p []float32) {
				for i, param := range k.Params {
					if param.Name == "feedback" || param.Name == "decay" || param.Name == "time" {
						p[i] = param.Max
					}
				}
			})
			if p := peak(out[len(out)-Rate:]); p > 1e-5 {
				t.Errorf("%.0f s after the sound stopped it still makes %.1f dB", float64(tail)/Rate, 20*math.Log10(p))
			}
		})
	}
}

// BenchmarkKinds measures the time a block takes, against 667 µs.
func BenchmarkKinds(b *testing.B) {
	in := guitar(1, 110)
	var ctx Context
	ctx.Tempo = 120
	for _, k := range Kinds() {
		if k.Files != "" {
			continue
		}
		b.Run(k.Name, func(b *testing.B) {
			block, p := k.New(), k.Defaults()
			x := make([]float32, Frames)
			start := time.Now()
			for i := range b.N {
				copy(x, in[(i*Frames)%(len(in)-Frames):])
				block.Process(x, p, &ctx)
			}
			b.ReportMetric(100*float64(time.Since(start))/float64(b.N)/float64(667*time.Microsecond), "%block")
		})
	}
}

// wav writes 32-bit float mono at the rate.
func wav(t *testing.T, name string, x []float32) {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	b = binary.LittleEndian.AppendUint32(b, 16)
	for _, v := range []uint16{3, 1} {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	b = binary.LittleEndian.AppendUint32(b, Rate)
	b = binary.LittleEndian.AppendUint32(b, Rate*4)
	b = binary.LittleEndian.AppendUint16(b, 4)
	b = binary.LittleEndian.AppendUint16(b, 32)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(4*len(x)))
	for _, v := range x {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
