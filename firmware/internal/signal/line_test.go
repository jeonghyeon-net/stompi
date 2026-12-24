package signal

import (
	"math"
	"math/cmplx"
	"testing"
)

// spun is how large a wave is in a sound, and at which angle, after a fade in and out.
func spun(samples []float32, hertz float64) complex128 {
	var sum complex128
	var whole float64
	for i, v := range samples {
		fade := 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(samples))) + 0.08*math.Cos(4*math.Pi*float64(i)/float64(len(samples)))
		sum += complex(fade*float64(v), 0) * cmplx.Exp(complex(0, -2*math.Pi*hertz*float64(i)/Rate))
		whole += fade
	}
	return 2 * sum / complex(whole, 0)
}

func tone(frames int, hertz float64) []float32 {
	samples := make([]float32, frames)
	for i := range samples {
		samples[i] = float32(math.Sin(2 * math.Pi * hertz * float64(i) / Rate))
	}
	return samples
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

func TestTrackReads(t *testing.T) {
	for _, hertz := range []float64{100, 1000, 3000, 5000, 8000, 10000, 14000} {
		in := tone(Rate/2, hertz)
		for _, seconds := range []float32{0.0002, 0.0051234, 0.33333} {
			track := NewTrack(0.4)
			sway := make([]float32, 32)
			var out, want [Rate / 2]float32
			for at := 0; at+32 <= len(in); at += 32 {
				for i := range sway {
					sway[i] = float32(0.0001 * math.Sin(2*math.Pi*3*float64(at+i)/Rate))
				}
				track.Next(32)
				track.Write(in[at:at+32], 0)
				track.Read(out[at:at+32], seconds, sway)
				for i := range sway {
					past := float64(at+i)/Rate - float64(seconds) - float64(sway[i])
					want[at+i] = float32(math.Sin(2 * math.Pi * hertz * past))
				}
			}
			from := int(seconds*Rate) + 100
			t.Logf("%5.0f Hz, %.4f s: %.1f dB", hertz, seconds, less(out[from:len(in)-32], want[from:len(in)-32]))
		}
	}
}

func played(in, clock []float32, block int, head *Head, most float32) []float32 {
	track := NewClocked(most, clock[0])
	out := make([]float32, len(in))
	for at := 0; at < len(in); at += block {
		end := min(at+block, len(in))
		track.Roll(clock[at:end])
		head.Play(track, out[at:end])
		track.Write(in[at:end], 0)
	}
	return out
}

func steady(frames int, value float32) []float32 {
	values := make([]float32, frames)
	for i := range values {
		values[i] = value
	}
	return values
}

func TestHeadHolds(t *testing.T) {
	for _, clock := range []float32{10e3, 25e3, 40e3, 46e3, 47.9e3, 48.1e3, 50e3, 60e3, 100e3, 400e3} {
		for _, hertz := range []float64{1000, 3000, 8000} {
			in := tone(Rate/2, hertz)
			out := played(in, steady(len(in), clock), 32, &Head{Distance: 1024, Holds: true, Left: 0.1}, 0.2)
			end := out[Rate/4:]
			got := spun(end, hertz) / spun(in[Rate/4:], hertz)
			turn := cmplx.Exp(complex(0, -2*math.Pi*hertz/float64(clock)))
			x := math.Pi * hertz / float64(clock)
			want := 0.9 / (1 - 0.1*turn) * cmplx.Exp(complex(0, -2*x*1024.5)) * complex(math.Sin(x)/x, 0)
			t.Logf("clock %6.0f, %5.0f Hz: %.2f dB, %.2f wanted, error %.1f; image %.1f", clock, hertz, 20*math.Log10(cmplx.Abs(got)), 20*math.Log10(cmplx.Abs(want)), 20*math.Log10(cmplx.Abs(got-want)), 20*math.Log10(cmplx.Abs(spun(end, math.Abs(float64(clock)-hertz)))))
		}
	}
}

func BenchmarkTrack(b *testing.B) {
	in := tone(Rate, 440)
	for name, clock := range map[string]float32{"slow": 12e3, "fast": 100e3} {
		b.Run(name, func(b *testing.B) {
			speed, out := steady(32, clock), make([]float32, 32)
			track, head := NewClocked(0.7, clock), &Head{Distance: 1024, Holds: true, Left: 0.1}
			for i := range b.N {
				track.Roll(speed)
				track.Write(in[i*32%(Rate-32):][:32], 0)
				head.Play(track, out)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
		})
	}
	b.Run("direct", func(b *testing.B) {
		sway, out := make([]float32, 32), make([]float32, 32)
		track := NewTrack(0.7)
		for i := range b.N {
			track.Next(32)
			track.Write(in[i*32%(Rate-32):][:32], 0)
			track.Read(out, 0.0101, sway)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
	})
}
