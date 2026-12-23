package signal

import (
	"encoding/binary"
	"math"
	"math/cmplx"
	"testing"
)

func TestResample(t *testing.T) {
	for _, from := range []int{22050, 44100, 47123, 88200, 96000, 192000} {
		for _, frequency := range []float64{100, 1000, 9000} {
			samples := make([]float32, from/10)
			for i := range samples {
				samples[i] = float32(math.Sin(2 * math.Pi * frequency * float64(i) / float64(from)))
			}
			output := Resample(samples, float64(from)/Rate)
			var worst float64
			for n := 200; n < len(output)-200; n++ { // away from the ends
				worst = max(worst, math.Abs(float64(output[n])-math.Sin(2*math.Pi*frequency*float64(n)/Rate)))
			}
			if worst > 1e-4 {
				t.Errorf("%d Hz from %d: off by %.1e", int(frequency), from, worst)
			}
		}
	}
}

// floatWAV makes a WAV file of 32-bit floating point, mono.
func floatWAV(samples []float64, rate int) []byte {
	data := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x03\x00\x01\x00")
	data = binary.LittleEndian.AppendUint32(data, uint32(rate))
	data = binary.LittleEndian.AppendUint32(data, uint32(rate*4))
	data = append(data, 4, 0, 32, 0)
	data = append(data, "data"...)
	data = binary.LittleEndian.AppendUint32(data, uint32(4*len(samples)))
	for _, v := range samples {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(float32(v)))
	}
	return data
}

func TestReadImpulse(t *testing.T) {
	samples := make([]float64, 60000)
	for i := 500; i < 52000; i++ {
		samples[i] = math.Exp(-float64(i-500)/4000) * math.Cos(float64(i))
	}
	samples[490] = 1e-4 // below -60 dB: silence
	all, err := ReadImpulse(floatWAV(samples, Rate))
	if err != nil {
		t.Fatal(err)
	}
	response := all[0]
	if response[0] != 0 || response[3] != 0 || response[4] == 0 {
		t.Errorf("starts with %v: want 4 silent frames before it", response[:6])
	}
	if seconds := float64(len(response)) / Rate; seconds < 0.9 || seconds > 1 { // e^-11.5 is -100 dB
		t.Errorf("%.2f s are left", seconds)
	}
}

// A response that starts with its first frame, at any rate, keeps its lows and its
// highs up to 20 kHz.
func TestReadImpulseRates(t *testing.T) {
	loud := func(response []float64, frequency, rate float64) float64 {
		var sum complex128
		for i, v := range response {
			sum += complex(v, 0) * cmplx.Exp(complex(0, -2*math.Pi*frequency*float64(i)/rate))
		}
		return 20 * math.Log10(cmplx.Abs(sum))
	}
	for _, rate := range []float64{44100, 48000, 88200, 96000, 192000} {
		samples := make([]float64, int(rate/10))
		for i := range samples {
			at := float64(i) / rate
			samples[i] = math.Exp(-at*4000)*math.Cos(at*20000) - 0.2*math.Exp(-at*300)*math.Sin(at*700)
		}
		all, err := ReadImpulse(floatWAV(samples, int(rate)))
		if err != nil {
			t.Fatal(err)
		}
		var response []float64
		for _, v := range all[0] {
			response = append(response, float64(v))
		}
		level := loud(response, 1000, Rate) - loud(samples, 1000, rate)
		for _, frequency := range []float64{30, 60, 100, 5000, 10000, 15000, 20000} {
			limit := 0.5
			if rate < Rate && frequency > 15000 {
				limit = 1.5 // four frames before the start are not all that a filter so steep rings
			}
			if d := loud(response, frequency, Rate) - loud(samples, frequency, rate) - level; math.Abs(d) > limit {
				t.Errorf("%v Hz from %v is %.2f dB off", frequency, rate, d)
			}
		}
	}
}

// One side of a stereo file that holds nothing leaves a response for both.
func TestReadImpulseSides(t *testing.T) {
	sound := make([]byte, 8000)
	for _, side := range []int{0, 2} {
		clear(sound)
		sound[400+side], sound[401+side] = 0, 64
		file := wave("RIFF", "fmt ", 16, format(2, Rate, 16), "data", len(sound), string(sound))
		if all, err := ReadImpulse(file); err != nil || len(all) != 1 || all[0][4] < 0.5 {
			t.Errorf("sound at %d: %d channels, %v", side, len(all), err)
		}
	}
}

func TestMinimumPhase(t *testing.T) {
	// a zero outside of the circle goes to its mirror inside
	response := make([]float32, 3000)
	response[700], response[701], response[702] = 0.5, 1, 0.1
	minimum := MinimumPhase(response)
	var early, all float64
	for i, v := range minimum {
		all += float64(v * v)
		if i < 3 {
			early += float64(v * v)
		}
	}
	if math.Abs(all-1.26) > 1e-3 || early < 0.99*all {
		t.Errorf("energy %.4f, %.4f of it at the start", all, early)
	}
}

func BenchmarkReadImpulse(b *testing.B) {
	samples := make([]float64, 960000)
	for i := range samples {
		samples[i] = math.Cos(float64(i)) * math.Exp(-float64(i)/2e5)
	}
	file := floatWAV(samples, 96000)
	for b.Loop() {
		if _, err := ReadImpulse(file); err != nil {
			b.Fatal(err)
		}
	}
}

// wave makes a WAV file of chunks as they are given: a name, a size, which need
// not be that of what follows, and that.
func wave(id string, chunks ...any) []byte {
	data := append([]byte(id), "\xff\xff\xff\xffWAVE"...)
	for i := 0; i < len(chunks); i += 3 {
		data = append(data, chunks[i].(string)...)
		data = binary.LittleEndian.AppendUint32(data, uint32(chunks[i+1].(int)))
		data = append(data, chunks[i+2].(string)...)
	}
	return data
}

// format is the fmt chunk of PCM.
func format(channels, rate, bits int) string {
	data := binary.LittleEndian.AppendUint16([]byte{1, 0}, uint16(channels))
	data = binary.LittleEndian.AppendUint32(data, uint32(rate))
	data = binary.LittleEndian.AppendUint32(data, uint32(rate*channels*bits/8))
	data = binary.LittleEndian.AppendUint16(data, uint16(channels*bits/8))
	return string(binary.LittleEndian.AppendUint16(data, uint16(bits)))
}

func TestWAVHeaders(t *testing.T) {
	mono, sound := format(1, 48000, 16), "\x00\x40\x00\xc0\x00\x20\x00\x10" // 0.5, -0.5, 0.25 and 0.125
	large := binary.LittleEndian.AppendUint64(make([]byte, 8), 8)
	for name, test := range map[string]struct {
		file             []byte
		channels, frames int
	}{
		"plain":                {wave("RIFF", "fmt ", 16, mono, "data", 8, sound), 1, 4},
		"64-bit":               {wave("RF64", "ds64", 28, string(append(large, make([]byte, 12)...)), "fmt ", 16, mono, "data", 0xffffffff, sound), 1, 4},
		"broadcast":            {wave("BW64", "fmt ", 16, mono, "data", 0xffffffff, sound), 1, 4},
		"odd chunk":            {wave("RIFF", "junk", 3, "abc\x00", "fmt ", 16, mono, "data", 8, sound), 1, 4},
		"odd chunk, not even":  {wave("RIFF", "junk", 3, "abc", "fmt ", 16, mono, "data", 8, sound), 1, 4},
		"data first":           {wave("RIFF", "data", 8, sound, "fmt ", 16, mono), 1, 4},
		"data of no size":      {wave("RIFF", "fmt ", 16, mono, "data", 0, sound), 1, 4},
		"data cut short":       {wave("RIFF", "fmt ", 16, mono, "data", 800, sound[:5]), 1, 2},
		"stereo":               {wave("RIFF", "fmt ", 16, format(2, 48000, 16), "data", 8, sound), 2, 2},
		"three channels":       {wave("RIFF", "fmt ", 16, format(3, 48000, 16), "data", 8, sound), 2, 1},
		"four channels":        {wave("RIFF", "fmt ", 16, format(4, 48000, 16), "data", 8, sound), 4, 1},
		"eight channels":       {wave("RIFF", "fmt ", 16, format(8, 48000, 8), "data", 8, sound), 2, 1},
		"20 bits in 24":        {wave("RIFF", "fmt ", 16, format(1, 48000, 20), "data", 6, sound[:6]), 1, 2},
		"24 bits in 32":        {wave("RIFF", "fmt ", 16, format(1, 48000, 24)[:12]+"\x04\x00\x18\x00", "data", 8, sound), 1, 2},
		"no format":            {wave("RIFF", "data", 8, sound), 0, 0},
		"no channels":          {wave("RIFF", "fmt ", 16, format(0, 48000, 16), "data", 8, sound), 0, 0},
		"no rate":              {wave("RIFF", "fmt ", 16, format(1, 0, 16), "data", 8, sound), 0, 0},
		"no bits":              {wave("RIFF", "fmt ", 16, format(1, 48000, 0), "data", 8, sound), 0, 0},
		"no data":              {wave("RIFF", "fmt ", 16, mono), 0, 0},
		"compressed":           {wave("RIFF", "fmt ", 16, "\x55"+mono[1:], "data", 8, sound), 0, 0},
		"another kind of file": {[]byte("FORM\x00\x00\x00\x00AIFFCOMM"), 0, 0},
	} {
		channels, rate, err := ReadWAV(test.file, 30)
		if (err != nil) != (test.channels == 0) || len(channels) != test.channels {
			t.Errorf("%s: %d channels, %v", name, len(channels), err)
			continue
		}
		if err == nil && (rate != 48000 || len(channels[0]) != test.frames) {
			t.Errorf("%s: %d frames at %d Hz", name, len(channels[0]), rate)
		}
		if err == nil && test.frames == 4 && channels[0][1] != -0.5 {
			t.Errorf("%s: it plays %v", name, channels[0])
		}
	}
}

func FuzzReadImpulse(f *testing.F) {
	sound := string(make([]byte, 400)) + "\x00\x40\x00\xc0\x00\x20\x00\x10" + string(make([]byte, 400))
	for _, id := range []string{"RIFF", "RF64"} {
		for _, bits := range []int{8, 16, 24, 32} {
			f.Add(wave(id, "junk", 3, "abc", "fmt ", 16, format(1+bits/8, 44100, bits), "data", len(sound), sound))
		}
	}
	f.Add(floatWAV([]float64{0, 1, -0.5, 1e30, 0.1}, 96000))
	f.Fuzz(func(t *testing.T, data []byte) {
		channels, err := ReadImpulse(data)
		if err != nil {
			return
		}
		for _, samples := range channels {
			for _, v := range samples {
				if v-v != 0 {
					t.Fatal("the response holds what is no number")
				}
			}
		}
	})
}
