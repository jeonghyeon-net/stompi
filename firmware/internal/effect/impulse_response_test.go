package effect

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// cabinetResponse makes a cabinet of sorts: noise that dies away, through a low
// cut and a low pass at bright Hz, after some silence.
func cabinetResponse(rate int, bright float64, seconds float64) []float64 {
	random := rand.New(rand.NewPCG(11, uint64(bright)))
	response := make([]float64, int(seconds*float64(rate)))
	var low, high, high2 signal.StateVariable
	scale := Rate / float32(rate) // the filters think at 48 kHz
	low.Tune(90*scale, 0.7)
	high.Tune(float32(bright)*scale, 0.9)
	high2.Tune(float32(bright)*scale, 0.6)
	for i := 100; i < len(response); i++ {
		v := float32((random.Float64()*2 - 1) * math.Exp(-float64(i-100)/(0.004*float64(rate))))
		_, _, v = low.Process(v)
		v, _, _ = high.Process(v)
		v, _, _ = high2.Process(v)
		response[i] = 0.3 * float64(v)
	}
	return response
}

// encode makes a WAV file of the same samples in each channel: format 1 (PCM) or 3
// (floating point), and extensible or not.
func encode(samples []float64, rate, format, bits, channels int, extensible bool) []byte {
	var encoded []byte
	for _, value := range samples {
		for range channels {
			switch {
			case format == 3 && bits == 32:
				encoded = binary.LittleEndian.AppendUint32(encoded, math.Float32bits(float32(value)))
			case format == 3:
				encoded = binary.LittleEndian.AppendUint64(encoded, math.Float64bits(value))
			default:
				s := uint32(int32(min(max(value, -1), 1-1e-9) * (1 << 31)))
				for b := 32 - bits; b < 32; b += 8 {
					encoded = append(encoded, byte(s>>b))
				}
			}
		}
	}
	tag := format
	if extensible {
		tag = 0xfffe
	}
	description := binary.LittleEndian.AppendUint16(nil, uint16(tag))
	description = binary.LittleEndian.AppendUint16(description, uint16(channels))
	description = binary.LittleEndian.AppendUint32(description, uint32(rate))
	description = binary.LittleEndian.AppendUint32(description, uint32(rate*channels*bits/8))
	description = binary.LittleEndian.AppendUint16(description, uint16(channels*bits/8))
	description = binary.LittleEndian.AppendUint16(description, uint16(bits))
	if extensible {
		description = append(description, 22, 0)
		description = binary.LittleEndian.AppendUint16(description, uint16(bits))
		description = binary.LittleEndian.AppendUint32(description, 3) // front left and right
		description = binary.LittleEndian.AppendUint16(description, uint16(format))
		description = append(description, "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"...)
	}
	chunk := func(bits []byte, id string, body []byte) []byte {
		bits = append(bits, id...)
		bits = binary.LittleEndian.AppendUint32(bits, uint32(len(body)))
		bits = append(bits, body...)
		if len(body)%2 == 1 {
			bits = append(bits, 0)
		}
		return bits
	}
	data := []byte("RIFF\x00\x00\x00\x00WAVE")
	data = chunk(data, "fmt ", description)
	data = chunk(data, "LIST", []byte("INFOjunk!")) // odd, to be skipped
	data = chunk(data, "data", encoded)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	return data
}

// interleave makes a stereo file of two channels.
func interleave(left, right []float64, rate int) []byte {
	both := make([]float64, 0, 2*len(left))
	for i := range left {
		both = append(both, left[i], right[i])
	}
	data := encode(both, rate, 3, 32, 1, false)
	data[22] = 2
	binary.LittleEndian.PutUint16(data[32:], 8)
	return data
}

// roomResponse makes a response that dies away by 60 dB in so many seconds.
func roomResponse(rate int, seconds float64, seed uint64) []float64 {
	random := rand.New(rand.NewPCG(seed, 1))
	response := make([]float64, int(seconds*float64(rate)))
	low := 0.0
	for i := range response {
		low += 0.4 * (random.NormFloat64() - low)
		response[i] = 0.3 * low * math.Exp(-6.9*float64(i)/float64(len(response)))
	}
	return response
}

func loaded(t testing.TB, file []byte) *impulseResponse {
	t.Helper()
	cabinet := Find("impulse-response").New().(*impulseResponse)
	if err := cabinet.Load("test.wav", file); err != nil {
		t.Fatal(err)
	}
	return cabinet
}

func resampled(samples []float64, step float64) []float64 {
	output := make([]float32, len(samples))
	for i, v := range samples {
		output[i] = float32(v)
	}
	var out []float64
	for _, v := range signal.Resample(output, step) {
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
			stereo, knobs := load(t, kind, data).(Stereo), Find(kind).Defaults()
			knobs[Find(kind).index("mix")] = 100
			var sound [2][]float32
			for i := range sound {
				sound[i] = make([]float32, 512)
			}
			sound[side][0] = 1
			for n := 0; n < 512; n += Frames {
				stereo.ProcessStereo(sound[0][n:n+Frames], sound[1][n:n+Frames], knobs, &Context{Tempo: 120})
			}
			for to, samples := range sound {
				want, loudest := delays[2*side+to], 0
				for i, v := range samples {
					if v > samples[loudest] {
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

func TestCabinetFormats(t *testing.T) {
	kind := Find("impulse-response")
	in := guitar(2, 82.4, 196, 329.6)
	// before a file it leaves the sound alone
	if out := play(kind.New(), kind, in, nil); peak(out) != peak(in) || rootMeanSquare(out) != rootMeanSquare(in) {
		t.Error("it changes the sound before it loads a file")
	}
	var levels []float64
	impulse := cabinetResponse(192000, 5000, 0.1)
	for _, format := range []struct {
		rate, format, bits, channels int
		extensible                   bool
	}{
		{48000, 1, 16, 1, false}, {44100, 1, 24, 2, false}, {96000, 3, 32, 1, false},
		{88200, 1, 32, 2, true}, {192000, 3, 32, 2, true}, {48000, 3, 64, 1, false}, {48000, 1, 24, 1, true},
	} {
		name := strconv.Itoa(format.rate) + "/" + strconv.Itoa(format.format) + "/" + strconv.Itoa(format.bits) + "/" + strconv.Itoa(format.channels)
		file := encode(resampled(impulse, 192000/float64(format.rate)), format.rate, format.format, format.bits, format.channels, format.extensible)
		cabinet := loaded(t, file)
		random := rand.New(rand.NewPCG(3, 4))
		out := play(cabinet, kind, in, func(frame int, knobs []float32) {
			if frame%(Rate/50) < Frames {
				for i, parameter := range kind.Parameters {
					knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
				}
			}
		})
		if p := peak(out); p > 8 {
			t.Errorf("%s: with knobs turned at random it reaches %.2f", name, p)
		}
		out = play(loaded(t, file), kind, in, nil)
		levels = append(levels, 20*math.Log10(rootMeanSquare(out)))
	}
	// the same cabinet at any rate and in any format is as loud
	for _, l := range levels {
		if math.Abs(l-levels[0]) > 0.2 {
			t.Errorf("the same cabinet comes out at %.2f dB", levels)
			break
		}
	}
	for _, bad := range [][]byte{nil, []byte("RIFF\x04\x00\x00\x00WAVE"), encode(make([]float64, 100), 48000, 1, 16, 1, false)} {
		if err := kind.New().(Loader).Load("bad.wav", bad); err == nil {
			t.Errorf("loads a bad file of %d bytes", len(bad))
		}
	}
}

// TestCabinetConvolves checks the block against a plain convolution with the
// response it loaded.
func TestCabinetConvolves(t *testing.T) {
	file := encode(cabinetResponse(48000, 4000, 0.5), 48000, 3, 32, 1, false)
	all, err := signal.ReadImpulse(file)
	if err != nil {
		t.Fatal(err)
	}
	response := all[0]
	kind := Find("impulse-response")
	in := guitar(1, 110, 220)
	got := play(loaded(t, file), kind, in, nil)
	var worst, most float64
	for n := range got {
		var sum float64
		for i := 0; i < len(response) && i <= n; i++ {
			sum += float64(response[i]) * float64(in[n-i])
		}
		worst = max(worst, math.Abs(float64(got[n])-sum))
		most = max(most, math.Abs(sum))
	}
	if worst/most > 1e-5 {
		t.Errorf("off by %.1e of the peak", worst/most)
	}
}

// TestCabinetLoudness loads very different cabinets: each must play a
// guitar within 1 dB of the others.
func TestCabinetLoudness(t *testing.T) {
	kind := Find("impulse-response")
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	var levels []float64
	for _, impulse := range [][]float64{
		cabinetResponse(48000, 1800, 0.1),       // dark
		cabinetResponse(48000, 9000, 0.1),       // bright
		cabinetResponse(48000, 4000, 0.02),      // short
		cabinetResponse(48000, 3000, 0.4),       // long
		cabinetResponse(48000, 6000, 0.4)[:200], // very short
	} {
		out := play(loaded(t, encode(impulse, 48000, 3, 32, 1, false)), kind, in, nil)
		levels = append(levels, 20*math.Log10(rootMeanSquare(out)))
	}
	var mean float64
	for _, l := range levels {
		mean += l / float64(len(levels))
	}
	t.Logf("levels %.2f dB, the guitar %.2f dB", levels, 20*math.Log10(rootMeanSquare(in)))
	for _, l := range levels {
		if math.Abs(l-mean) > 1 {
			t.Errorf("the cabinets come out at %.2f dB", levels)
			break
		}
	}
}

func TestCabinetAllocations(t *testing.T) {
	kind := Find("impulse-response")
	cabinet, knobs := loaded(t, encode(cabinetResponse(48000, 5000, 0.3), 48000, 1, 24, 2, false)), kind.Defaults()
	samples := make([]float32, Frames)
	var context Context
	if n := testing.AllocsPerRun(100, func() { cabinet.Process(samples, knobs, &context) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
