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
			most := -70.0
			if hertz > 8000 {
				most = -30
			}
			if apart := less(out[from:len(in)-32], want[from:len(in)-32]); apart > most {
				t.Errorf("%.0f Hz, %.4f s ago: error of %.1f dB", hertz, seconds, apart)
			}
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
			// Above the rate the delay of what is left behind is not quite right, so only the size counts.
			if apart := decibels(cmplx.Abs(got) / cmplx.Abs(want)); math.Abs(apart) > 0.07 {
				t.Errorf("clock %.0f, %.0f Hz: %.2f dB apart", clock, hertz, apart)
			}
			if apart := decibels(cmplx.Abs(got - want)); clock < Rate && apart > -69 {
				t.Errorf("clock %.0f, %.0f Hz: error of %.1f dB", clock, hertz, apart)
			}
			if image := math.Abs(float64(clock) - hertz); clock <= 25e3 {
				y := math.Pi * image / float64(clock)
				level := decibels(cmplx.Abs(spun(end, image)) / (0.9 / cmplx.Abs(1-0.1*turn) * math.Sin(y) / y))
				if math.Abs(level) > 1 && image < 18000 {
					t.Errorf("clock %.0f, %.0f Hz: image %.2f dB apart", clock, hertz, level)
				}
			}
		}
	}
}

// passed is what a head at a distance should hear of a wave, if the line moves by speed in each
// frame and always did by the first.
func passed(speed []float32, distance, hertz float64) (want []float32, ago []float64) {
	way := make([]float64, len(speed)+1)
	for i, v := range speed {
		way[i+1] = way[i] + float64(v)/Rate
	}
	want, ago = make([]float32, len(speed)), make([]float64, len(speed))
	from := 0
	for i := range speed {
		// Where the line stood, counted from the end of the first frame.
		target := way[i+1] - way[1] - distance
		place := target / way[1]
		if target > 0 {
			for way[from+2]-way[1] <= target {
				from++
			}
			place = float64(from) + (target-way[from+1]+way[1])/(way[from+2]-way[from+1])
		}
		want[i], ago[i] = float32(math.Sin(2*math.Pi*hertz*place/Rate)), float64(i)-place
	}
	return want, ago
}

func swept(frames int, low, high, times float64) []float32 {
	clock := make([]float32, frames)
	for i := range clock {
		part := 0.5 - 0.5*math.Cos(2*math.Pi*times*float64(i)/Rate)
		clock[i] = float32(low * math.Pow(high/low, part))
	}
	return clock
}

func TestHeadFollowsClock(t *testing.T) {
	leap := swept(Rate/2, 40e3, 40e3, 0)
	for i := range leap[Rate/4:] {
		leap[Rate/4+i] = 125e3
	}
	for name, clock := range map[string][]float32{
		"over an octave and a half, 5 times a second": swept(Rate/2, 60e3, 200e3, 5),
		"from end to end twice a second":              swept(Rate/2, 40e3, 500e3, 2),
		"back and forth 14 times":                     swept(Rate/2, 85e3, 256e3, 14),
		"at a leap within a frame":                    leap,
	} {
		want, _ := passed(clock, 512, 1000)
		out := played(tone(Rate/2, 1000), clock, 32, &Head{Distance: 512}, 0.2)
		// The wave begins at the first frame, and before it there was silence.
		if apart := less(out[2000:], want[2000:]); apart > -62 {
			t.Errorf("%s: error of %.1f dB", name, apart)
		}
	}
}

func TestLeapFoldsNothingBack(t *testing.T) {
	clock := steady(Rate, 10e3)
	for i := range clock[Rate/2:] {
		clock[Rate/2+i] = 125e3
	}
	// 3 kHz become 37.5 kHz, which nobody hears and which must not come back as 10.5.
	out := played(tone(Rate, 3000), clock, 32, &Head{Distance: 2048}, 0.3)
	heard := out[Rate/2+100 : Rate/2+700]
	var most float32
	for _, v := range heard {
		most = max(most, v, -v)
	}
	if level := decibels(float64(most)); level > -65 {
		t.Errorf("%.1f dB of a wave above hearing", level)
	}
	// 500 Hz become 6250 without a step.
	out = played(tone(Rate, 500), clock, 32, &Head{Distance: 2048}, 0.3)
	want, _ := passed(clock, 2048, 500)
	if apart := less(out[Rate/2-1000:Rate/2+700], want[Rate/2-1000:Rate/2+700]); apart > -50 {
		t.Errorf("error of %.1f dB round the leap", apart)
	}
}

func TestBlocksDoNotCount(t *testing.T) {
	in, clock := tone(Rate/2, 700), swept(Rate/2, 8e3, 125e3, 3)
	head := Head{Distance: 1024, Holds: true, Left: 0.1, Grain: 1.0 / 2048}
	first := head
	want := played(in, clock, 32, &first, 0.3)
	for _, block := range []int{1, 16, 256} {
		again := head
		if apart := less(played(in, clock, block, &again, 0.3), want); apart > -100 {
			t.Errorf("blocks of %d: %.1f dB apart", block, apart)
		}
	}
}

func TestTrackForgetsWhatIsNoNumber(t *testing.T) {
	bad := []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), 0}
	in, clock := tone(Rate/4, 440), steady(Rate/4, 50e3)
	copy(in[1000:], bad)
	copy(clock[2000:], bad)
	for i, v := range played(in, clock, 16, &Head{Distance: 512, Holds: true}, 0.1) {
		if v-v != 0 || v > 2 || v < -2 {
			t.Fatalf("frame %d is %v", i, v)
		}
	}
}

func decibels(ratio float64) float64 { return 20 * math.Log10(ratio) }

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
	b.Run("leap", func(b *testing.B) { // a line written slowly, and heard 12.5 times as fast
		track := NewTrack(0.7)
		sum := float32(0)
		for i := range b.N * 32 {
			sum += track.at(float64(track.start-20000+i%1000), 12.5)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
		b.ReportMetric(float64(sum), "sum")
	})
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
