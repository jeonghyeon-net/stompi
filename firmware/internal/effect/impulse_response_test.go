package effect

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// cabinetIR makes a cabinet of sorts: noise that dies away, through a low
// cut and a low pass at bright Hz, after some silence.
func cabinetIR(rate int, bright float64, seconds float64) []float64 {
	r := rand.New(rand.NewPCG(11, uint64(bright)))
	h := make([]float64, int(seconds*float64(rate)))
	var low, high, high2 signal.StateVariable
	scale := Rate / float32(rate) // the filters think at 48 kHz
	low.Tune(90*scale, 0.7)
	high.Tune(float32(bright)*scale, 0.9)
	high2.Tune(float32(bright)*scale, 0.6)
	for i := 100; i < len(h); i++ {
		v := float32((r.Float64()*2 - 1) * math.Exp(-float64(i-100)/(0.004*float64(rate))))
		_, _, v = low.Process(v)
		v, _, _ = high.Process(v)
		v, _, _ = high2.Process(v)
		h[i] = 0.3 * float64(v)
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

// interleave makes a stereo file of two channels.
func interleave(l, r []float64, rate int) []byte {
	x := make([]float64, 0, 2*len(l))
	for i := range l {
		x = append(x, l[i], r[i])
	}
	b := encode(x, rate, 3, 32, 1, false)
	b[22] = 2
	binary.LittleEndian.PutUint16(b[32:], 8)
	return b
}

// roomIR makes a response that dies away by 60 dB in seconds.
func roomIR(rate int, seconds float64, seed uint64) []float64 {
	r := rand.New(rand.NewPCG(seed, 1))
	h := make([]float64, int(seconds*float64(rate)))
	low := 0.0
	for i := range h {
		low += 0.4 * (r.NormFloat64() - low)
		h[i] = 0.3 * low * math.Exp(-6.9*float64(i)/float64(len(h)))
	}
	return h
}

func loaded(t testing.TB, file []byte) *cabinet {
	t.Helper()
	c := Find("impulse-response").New().(*cabinet)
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
	for _, v := range signal.Resample(y, step) {
		out = append(out, float64(v))
	}
	return out
}

// Of four channels each side goes to both.
func TestTrueStereo(t *testing.T) {
	var file []float64
	delays := [4]int{0, 100, 200, 300} // left to left, left to right, right to left, right to right
	for frame := range 400 {
		for _, delay := range delays {
			v := 0.0
			if frame == delay {
				v = 0.5
			}
			file = append(file, v)
		}
	}
	data := encode(file, 48000, 3, 32, 1, false)
	data[22] = 4
	binary.LittleEndian.PutUint16(data[32:], 16)
	for _, kind := range []string{"impulse-response", "impulse-response-reverb"} {
		for side := range 2 {
			b, p := load(t, kind, data).(Stereo), Find(kind).Defaults()
			p[Find(kind).index("mix")] = 100
			var sound [2][]float32
			for i := range sound {
				sound[i] = make([]float32, 512)
			}
			sound[side][0] = 1
			for n := 0; n < 512; n += Frames {
				b.ProcessStereo(sound[0][n:n+Frames], sound[1][n:n+Frames], p, &Context{Tempo: 120})
			}
			for to, x := range sound {
				want, loudest := delays[2*side+to], 0
				for i, v := range x {
					if v > x[loudest] {
						loudest = i
					}
				}
				if d := loudest - want; d < 0 || d > 8 {
					t.Errorf("%s: from side %d to %d after %d frames, not %d", kind, side, to, loudest, want)
				}
			}
		}
	}
}

func rms(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

func TestCabinetFormats(t *testing.T) {
	k := Find("impulse-response")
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
// response it loaded.
func TestCabinetConvolves(t *testing.T) {
	file := encode(cabinetIR(48000, 4000, 0.5), 48000, 3, 32, 1, false)
	all, err := signal.ReadImpulse(file)
	if err != nil {
		t.Fatal(err)
	}
	h := all[0]
	k := Find("impulse-response")
	in := guitar(1, 110, 220)
	got := play(loaded(t, file), k, in, nil)
	var worst, most float64
	for n := range got {
		var y float64
		for i := 0; i < len(h) && i <= n; i++ {
			y += float64(h[i]) * float64(in[n-i])
		}
		worst = max(worst, math.Abs(float64(got[n])-y))
		most = max(most, math.Abs(y))
	}
	if worst/most > 1e-5 {
		t.Errorf("off by %.1e of the peak", worst/most)
	}
}

// TestCabinetLoudness loads very different cabinets: each must play a
// guitar within 1 dB of the others.
func TestCabinetLoudness(t *testing.T) {
	k := Find("impulse-response")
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
	k := Find("impulse-response")
	c, p := loaded(t, encode(cabinetIR(48000, 5000, 0.3), 48000, 1, 24, 2, false)), k.Defaults()
	x := make([]float32, Frames)
	var ctx Context
	if n := testing.AllocsPerRun(100, func() { c.Process(x, p, &ctx) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
