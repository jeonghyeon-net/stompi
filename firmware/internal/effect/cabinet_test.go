package effect

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// cabinetIR makes a cabinet of sorts: noise that dies away, through a low
// cut and a low pass at bright Hz, after some silence.
func cabinetIR(rate int, bright float64, seconds float64) []float64 {
	r := rand.New(rand.NewPCG(11, uint64(bright)))
	h := make([]float64, int(seconds*float64(rate)))
	var low, high, high2 dsp.Biquad
	scale := float64(Rate) / float64(rate) // the filters think at 48 kHz
	low.HighPass(90*scale, 0.7)
	high.LowPass(bright*scale, 0.9)
	high2.LowPass(bright*scale, 0.6)
	for i := 100; i < len(h); i++ {
		v := float32((r.Float64()*2 - 1) * math.Exp(-float64(i-100)/(0.004*float64(rate))))
		h[i] = 0.3 * float64(high2.Process(high.Process(low.Process(v))))
	}
	return h
}

// encode makes a WAV file of x in each channel: format 1 (PCM) or 3
// (floating point), and extensible or not.
func encode(x []float64, rate, format, bits, channels int, extensible bool) []byte {
	var data []byte
	for _, v := range x {
		for range channels {
			switch {
			case format == 3 && bits == 32:
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(float32(v)))
			case format == 3:
				data = binary.LittleEndian.AppendUint64(data, math.Float64bits(v))
			default:
				s := uint32(int32(min(max(v, -1), 1-1e-9) * (1 << 31)))
				for b := 32 - bits; b < 32; b += 8 {
					data = append(data, byte(s>>b))
				}
			}
		}
	}
	tag := format
	if extensible {
		tag = 0xfffe
	}
	fmt := binary.LittleEndian.AppendUint16(nil, uint16(tag))
	fmt = binary.LittleEndian.AppendUint16(fmt, uint16(channels))
	fmt = binary.LittleEndian.AppendUint32(fmt, uint32(rate))
	fmt = binary.LittleEndian.AppendUint32(fmt, uint32(rate*channels*bits/8))
	fmt = binary.LittleEndian.AppendUint16(fmt, uint16(channels*bits/8))
	fmt = binary.LittleEndian.AppendUint16(fmt, uint16(bits))
	if extensible {
		fmt = append(fmt, 22, 0)
		fmt = binary.LittleEndian.AppendUint16(fmt, uint16(bits))
		fmt = binary.LittleEndian.AppendUint32(fmt, 3) // front left and right
		fmt = binary.LittleEndian.AppendUint16(fmt, uint16(format))
		fmt = append(fmt, "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"...)
	}
	chunk := func(b []byte, id string, body []byte) []byte {
		b = append(b, id...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(body)))
		b = append(b, body...)
		if len(body)%2 == 1 {
			b = append(b, 0)
		}
		return b
	}
	b := []byte("RIFF\x00\x00\x00\x00WAVE")
	b = chunk(b, "fmt ", fmt)
	b = chunk(b, "LIST", []byte("INFOjunk!")) // odd, to be skipped
	b = chunk(b, "data", data)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

func loaded(t testing.TB, file []byte) *cabinet {
	t.Helper()
	c := Find("cabinet").New().(*cabinet)
	if err := c.Load("test.wav", file); err != nil {
		t.Fatal(err)
	}
	return c
}

func resampled(x []float64, step float64) []float64 {
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = float32(v)
	}
	var out []float64
	for _, v := range dsp.Resample(y, step) {
		out = append(out, float64(v))
	}
	return out
}

func rms(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

func TestCabinetFormats(t *testing.T) {
	k := Find("cabinet")
	in := guitar(2, 82.4, 196, 329.6)
	// before a file it leaves the sound alone
	if out := play(k.New(), k, in, nil); peak(out) != peak(in) || rms(out) != rms(in) {
		t.Error("it changes the sound before it loads a file")
	}
	var levels []float64
	ir := cabinetIR(192000, 5000, 0.1)
	for _, f := range []struct {
		rate, format, bits, channels int
		extensible                   bool
	}{
		{48000, 1, 16, 1, false}, {44100, 1, 24, 2, false}, {96000, 3, 32, 1, false},
		{88200, 1, 32, 2, true}, {192000, 3, 32, 2, true}, {48000, 3, 64, 1, false}, {48000, 1, 24, 1, true},
	} {
		name := strconv.Itoa(f.rate) + "/" + strconv.Itoa(f.format) + "/" + strconv.Itoa(f.bits) + "/" + strconv.Itoa(f.channels)
		file := encode(resampled(ir, 192000/float64(f.rate)), f.rate, f.format, f.bits, f.channels, f.extensible)
		b := loaded(t, file)
		r := rand.New(rand.NewPCG(3, 4))
		out := play(b, k, in, func(n int, p []float32) {
			if n%(Rate/50) < Frames {
				for i, param := range k.Params {
					p[i] = param.Min + r.Float32()*(param.Max-param.Min)
				}
			}
		})
		if p := peak(out); p > 8 {
			t.Errorf("%s: with knobs turned at random it reaches %.2f", name, p)
		}
		out = play(loaded(t, file), k, in, nil)
		levels = append(levels, 20*math.Log10(rms(out)))
	}
	// the same cabinet at any rate and in any format is as loud
	for _, l := range levels {
		if math.Abs(l-levels[0]) > 0.2 {
			t.Errorf("the same cabinet comes out at %.2f dB", levels)
			break
		}
	}
	for _, bad := range [][]byte{nil, []byte("RIFF\x04\x00\x00\x00WAVE"), encode(make([]float64, 100), 48000, 1, 16, 1, false)} {
		if err := k.New().(Loader).Load("bad.wav", bad); err == nil {
			t.Errorf("loads a bad file of %d bytes", len(bad))
		}
	}
}

// TestCabinetConvolves checks the block against a plain convolution with the
// response it loaded, through the same filters.
func TestCabinetConvolves(t *testing.T) {
	file := encode(cabinetIR(48000, 4000, 0.5), 48000, 3, 32, 1, false)
	all, err := dsp.ReadImpulse(file)
	if err != nil {
		t.Fatal(err)
	}
	h := all[0]
	k := Find("cabinet")
	in := guitar(1, 110, 220)
	got := play(loaded(t, file), k, in, nil)
	var low, high dsp.SVF
	low.Tune(20, math.Sqrt2/2)
	high.Tune(20000, math.Sqrt2/2)
	var worst, most float64
	for n := range got {
		var y float64
		for i := 0; i < len(h) && i <= n; i++ {
			y += float64(h[i]) * float64(in[n-i])
		}
		_, _, v := low.Process(float32(y))
		v, _, _ = high.Process(v)
		worst = max(worst, math.Abs(float64(got[n]-v)))
		most = max(most, math.Abs(float64(v)))
	}
	if worst/most > 1e-5 {
		t.Errorf("off by %.1e of the peak", worst/most)
	}
}

// TestCabinetLoudness loads very different cabinets: each must play a
// guitar within 1 dB of the others.
func TestCabinetLoudness(t *testing.T) {
	k := Find("cabinet")
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	var levels []float64
	for _, ir := range [][]float64{
		cabinetIR(48000, 1800, 0.1),       // dark
		cabinetIR(48000, 9000, 0.1),       // bright
		cabinetIR(48000, 4000, 0.02),      // short
		cabinetIR(48000, 3000, 0.4),       // long
		cabinetIR(48000, 6000, 0.4)[:200], // very short
	} {
		out := play(loaded(t, encode(ir, 48000, 3, 32, 1, false)), k, in, nil)
		levels = append(levels, 20*math.Log10(rms(out)))
	}
	var mean float64
	for _, l := range levels {
		mean += l / float64(len(levels))
	}
	t.Logf("levels %.2f dB, the guitar %.2f dB", levels, 20*math.Log10(rms(in)))
	for _, l := range levels {
		if math.Abs(l-mean) > 1 {
			t.Errorf("the cabinets come out at %.2f dB", levels)
			break
		}
	}
}

func TestCabinetAllocs(t *testing.T) {
	k := Find("cabinet")
	c, p := loaded(t, encode(cabinetIR(48000, 5000, 0.3), 48000, 1, 24, 2, false)), k.Defaults()
	x := make([]float32, Frames)
	var ctx Context
	if n := testing.AllocsPerRun(100, func() { c.Process(x, p, &ctx) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// BenchmarkCabinet measures a block, against 667 µs.
func BenchmarkCabinet(b *testing.B) {
	k := Find("cabinet")
	in := guitar(1, 110)
	for _, n := range []int{1024, 2048, 4096, 8192, 16384} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			ir := cabinetIR(48000, 5000, float64(n+96)/48000) // n taps once trimmed
			c, p := loaded(b, encode(ir, 48000, 3, 32, 1, false)), k.Defaults()
			x := make([]float32, Frames)
			var ctx Context
			start := time.Now()
			for i := 0; b.Loop(); i++ {
				copy(x, in[(i*Frames)%(len(in)-Frames):])
				c.Process(x, p, &ctx)
			}
			b.ReportMetric(100*float64(time.Since(start))/float64(b.N)/float64(667*time.Microsecond), "%block")
		})
	}
}
