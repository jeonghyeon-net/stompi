package dsp

import (
	"encoding/binary"
	"errors"
	"math"
)

// ReadWAV returns the first channel of a WAV file, from -1 to 1, and its
// rate: PCM of 16, 24 or 32 bits, or floating point of 32 or 64, plain or
// in WAVE_FORMAT_EXTENSIBLE. It reads no more than 4 seconds.
func ReadWAV(data []byte) ([]float64, int, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, errors.New("not a WAV file")
	}
	u16 := func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) }
	var format, channels, rate, bits int
	var samples []byte
	for b := data[12:]; len(b) >= 8; {
		id, size := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:]))
		b = b[8:]
		chunk := b[:min(size, len(b))]
		switch {
		case id == "fmt " && len(chunk) >= 16:
			format, channels, bits = u16(chunk), u16(chunk[2:]), u16(chunk[14:])
			rate = int(binary.LittleEndian.Uint32(chunk[4:]))
			if format == 0xfffe && len(chunk) >= 26 {
				format = u16(chunk[24:]) // the start of the GUID of the format within
			}
		case id == "data":
			samples = chunk
		}
		b = b[min(len(b), size+size&1):]
	}
	var read func([]byte) float64
	switch {
	case format == 1 && bits == 16:
		read = func(b []byte) float64 { return float64(int16(binary.LittleEndian.Uint16(b))) / (1 << 15) }
	case format == 1 && bits == 24:
		read = func(b []byte) float64 {
			return float64(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)) / (1 << 31)
		}
	case format == 1 && bits == 32:
		read = func(b []byte) float64 { return float64(int32(binary.LittleEndian.Uint32(b))) / (1 << 31) }
	case format == 3 && bits == 32:
		read = func(b []byte) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))) }
	case format == 3 && bits == 64:
		read = func(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) }
	default:
		return nil, 0, errors.New("a kind of WAV file that cannot be read")
	}
	if channels < 1 || rate < 1 || samples == nil {
		return nil, 0, errors.New("a broken WAV file")
	}
	frame := channels * bits / 8
	x := make([]float64, min(len(samples)/frame, 4*rate))
	for i := range x {
		v := read(samples[i*frame:])
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, 0, errors.New("a WAV file with numbers that are not")
		}
		x[i] = v
	}
	return x, rate, nil
}

// Impulse reads an impulse response from a WAV file and readies it for a
// Convolver: at the rate, without the silence before it, no longer than
// taps (at most 32768), and as loud as any other.
//
// Of a stereo file it takes the left channel: that is one microphone as it
// was recorded, where the mid of two at different places could cancel
// highs. Most stereo cabinet files have the same in both anyway.
func Impulse(data []byte, taps int) ([]float32, error) {
	x, rate, err := ReadWAV(data)
	if err != nil {
		return nil, err
	}
	if rate < 44100 || rate > 192000 {
		return nil, errors.New("an impulse response needs a rate from 44.1 to 192 kHz")
	}
	peak := 0.0
	for _, v := range x {
		peak = max(peak, math.Abs(v))
	}
	if peak == 0 {
		return nil, errors.New("the impulse response is silent")
	}
	// from 4 frames at the rate before it rises above -60 dB, which keeps
	// its attack and phase
	start := 0
	for math.Abs(x[start]) < peak/1000 {
		start++
	}
	x = x[max(0, start-(4*rate+Rate-1)/Rate):]
	x = Resample(x[:min(len(x), (taps+64)*rate/Rate)], rate, Rate)
	if len(x) > taps {
		// a fade of 8 ms, half a Hann window, where it is cut
		x = x[:taps]
		fade := min(taps/4, Rate*8/1000)
		for i := range fade {
			c := math.Cos(0.5 * math.Pi * float64(i+1) / float64(fade))
			x[taps-fade+i] *= c * c
		}
	}
	g := 1 / loudness(x)
	h := make([]float32, len(x))
	for i, v := range x {
		h[i] = float32(min(max(g*v, -4), 4)) // no louder than +12 dB
	}
	return h, nil
}

// loudness returns the gain of an impulse response on noise from 80 Hz to
// 5 kHz falling by 1.5 dB an octave, about the spectrum of a guitar, so that
// cabinets play a guitar about as loud as each other and as the guitar
// alone. On all the energy, as on white noise, a dark cabinet would come out
// louder than a bright one, and on pink noise quieter.
func loudness(x []float64) float64 {
	n := 4096
	for n < len(x) {
		n *= 2
	}
	frame, spectrum := make([]float32, n), make([]float32, n)
	for i, v := range x {
		frame[i] = float32(v)
	}
	NewFFT(n).Forward(spectrum, frame)
	var power, weight float64
	for k := 80 * n / Rate; k <= 5000*n/Rate; k++ {
		re, im := place(k)
		w := 1 / math.Sqrt(float64(k))
		power += w * (float64(spectrum[re])*float64(spectrum[re]) + float64(spectrum[im])*float64(spectrum[im]))
		weight += w
	}
	return max(math.Sqrt(power/weight), 1e-6)
}

// Resample changes the rate of a sound, from one to another, by a sinc in a
// Kaiser window (beta 9) with 32 zero crossings each side, which passes up
// to 0.45 of the lower rate. It is for loading files, not for the audio
// loop. https://ccrma.stanford.edu/~jos/resample/
func Resample(x []float64, from, to int) []float64 {
	if from == to {
		return x
	}
	const zeros, beta = 32, 9.0
	cut := 0.9 * float64(min(from, to)) / float64(from) // of half the rate of x
	half := zeros / cut
	bessel := func(x float64) float64 {
		s, t := 1.0, 1.0
		for k := 1; k < 25; k++ {
			t *= x / (2 * float64(k))
			s += t * t
		}
		return s
	}
	norm := bessel(beta)
	y := make([]float64, len(x)*to/from)
	for n := range y {
		t := float64(n) * float64(from) / float64(to)
		var sum float64
		for i := max(0, int(math.Ceil(t-half))); i <= min(len(x)-1, int(t+half)); i++ {
			d := t - float64(i)
			sinc := cut
			if d != 0 {
				sinc = math.Sin(math.Pi*cut*d) / (math.Pi * d)
			}
			r := d / half
			sum += x[i] * sinc * bessel(beta*math.Sqrt(max(0, 1-r*r))) / norm
		}
		y[n] = sum
	}
	return y
}
