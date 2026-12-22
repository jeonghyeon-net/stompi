package signal

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestResample(t *testing.T) {
	for _, from := range []int{22050, 44100, 47123, 88200, 96000, 192000} {
		for _, hz := range []float64{100, 1000, 9000} {
			x := make([]float32, from/10)
			for i := range x {
				x[i] = float32(math.Sin(2 * math.Pi * hz * float64(i) / float64(from)))
			}
			y := Resample(x, float64(from)/Rate)
			var worst float64
			for n := 200; n < len(y)-200; n++ { // away from the ends
				worst = max(worst, math.Abs(float64(y[n])-math.Sin(2*math.Pi*hz*float64(n)/Rate)))
			}
			if worst > 1e-4 {
				t.Errorf("%d Hz from %d: off by %.1e", int(hz), from, worst)
			}
		}
	}
}

// floatWAV makes a WAV file of 32-bit floating point, mono.
func floatWAV(x []float64, rate int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x03\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*4))
	b = append(b, 4, 0, 32, 0)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(4*len(x)))
	for _, v := range x {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
	}
	return b
}

func TestReadImpulse(t *testing.T) {
	x := make([]float64, 60000)
	for i := 500; i < 52000; i++ {
		x[i] = math.Exp(-float64(i-500)/4000) * math.Cos(float64(i))
	}
	x[490] = 1e-4 // below -60 dB: silence
	all, err := ReadImpulse(floatWAV(x, Rate))
	if err != nil {
		t.Fatal(err)
	}
	h := all[0]
	if h[0] != 0 || h[3] != 0 || h[4] == 0 {
		t.Errorf("starts with %v: want 4 silent frames before it", h[:6])
	}
	if seconds := float64(len(h)) / Rate; seconds < 0.8 || seconds > 0.9 { // e^-10.4 is -90 dB
		t.Errorf("%.2f s are left", seconds)
	}
}

func TestMinimumPhase(t *testing.T) {
	// a zero outside of the circle goes to its mirror inside
	h := make([]float32, 3000)
	h[700], h[701], h[702] = 0.5, 1, 0.1
	m := MinimumPhase(h)
	var early, all float64
	for i, v := range m {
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
	x := make([]float64, 960000)
	for i := range x {
		x[i] = math.Cos(float64(i)) * math.Exp(-float64(i)/2e5)
	}
	file := floatWAV(x, 96000)
	for b.Loop() {
		if _, err := ReadImpulse(file); err != nil {
			b.Fatal(err)
		}
	}
}

// wave makes a WAV file of chunks as they are given: a name, a size, which need
// not be that of what follows, and that.
func wave(id string, chunks ...any) []byte {
	b := append([]byte(id), "\xff\xff\xff\xffWAVE"...)
	for i := 0; i < len(chunks); i += 3 {
		b = append(b, chunks[i].(string)...)
		b = binary.LittleEndian.AppendUint32(b, uint32(chunks[i+1].(int)))
		b = append(b, chunks[i+2].(string)...)
	}
	return b
}

// format is the fmt chunk of PCM.
func format(channels, rate, bits int) string {
	b := binary.LittleEndian.AppendUint16([]byte{1, 0}, uint16(channels))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*channels*bits/8))
	b = binary.LittleEndian.AppendUint16(b, uint16(channels*bits/8))
	return string(binary.LittleEndian.AppendUint16(b, uint16(bits)))
}

func TestWAVHeaders(t *testing.T) {
	mono, sound := format(1, 48000, 16), "\x00\x40\x00\xc0\x00\x20\x00\x10" // 0.5, -0.5, 0.25 and 0.125
	large := binary.LittleEndian.AppendUint64(make([]byte, 8), 8)
	for name, c := range map[string]struct {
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
		"no format":            {wave("RIFF", "data", 8, sound), 0, 0},
		"no channels":          {wave("RIFF", "fmt ", 16, format(0, 48000, 16), "data", 8, sound), 0, 0},
		"no rate":              {wave("RIFF", "fmt ", 16, format(1, 0, 16), "data", 8, sound), 0, 0},
		"no bits":              {wave("RIFF", "fmt ", 16, format(1, 48000, 0), "data", 8, sound), 0, 0},
		"no data":              {wave("RIFF", "fmt ", 16, mono), 0, 0},
		"compressed":           {wave("RIFF", "fmt ", 16, "\x55"+mono[1:], "data", 8, sound), 0, 0},
		"another kind of file": {[]byte("FORM\x00\x00\x00\x00AIFFCOMM"), 0, 0},
	} {
		channels, rate, err := ReadWAV(c.file, 30)
		if (err != nil) != (c.channels == 0) || len(channels) != c.channels {
			t.Errorf("%s: %d channels, %v", name, len(channels), err)
			continue
		}
		if err == nil && (rate != 48000 || len(channels[0]) != c.frames) {
			t.Errorf("%s: %d frames at %d Hz", name, len(channels[0]), rate)
		}
		if err == nil && c.frames == 4 && channels[0][1] != -0.5 {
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
		for _, x := range channels {
			for _, v := range x {
				if v-v != 0 {
					t.Fatal("the response holds what is no number")
				}
			}
		}
	})
}
