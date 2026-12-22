package signal

import (
	"errors"
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// longest is the most seconds of an impulse response that are read.
const longest = 30

// ReadImpulse reads an impulse response of one, two or four channels from a WAV
// file and readies it for a Convolver: at the rate, without the silence before
// and after it, and as loud as any other. The four are from left to left, from
// left to right, from right to left and from right to right.
func ReadImpulse(data []byte) ([][]float32, error) {
	channels, rate, err := ReadWAV(data, longest)
	if err != nil {
		return nil, err
	}
	if len(channels) == 2 && slices.Equal(channels[0], channels[1]) {
		channels = channels[:1]
	}
	var peak float32
	for _, x := range channels {
		for part := range gentle.Pieces(x) {
			for _, v := range part {
				peak = max(peak, v, -v)
			}
		}
	}
	if peak < 1e-20 {
		return nil, errors.New("the impulse response is silent")
	}
	for _, x := range channels {
		for part := range gentle.Pieces(x) {
			for i := range part {
				part[i] /= peak // which may be anything in floating point
			}
		}
	}
	peak = 1
	start, end := math.MaxInt, 0
	for _, x := range channels {
		// from 4 frames at the rate before it rises above -60 dB, which keeps
		// its attack and phase
		start = min(start, slices.IndexFunc(x, func(v float32) bool { return v > peak/1000 || v < -peak/1000 })&math.MaxInt)
		// to the last 10 ms above -90 dB, about the noise of 16 bits
		const noise = 3.2e-5
		n := rate / 100
		for at := (len(x) - 1) / n * n; at > end; at -= n {
			var power float64
			part := x[at:min(at+n, len(x))]
			for _, v := range part {
				power += float64(v) * float64(v)
			}
			if math.Sqrt(power/float64(len(part))) > noise*float64(peak) {
				end = at + n
			}
		}
	}
	start = max(0, start-(4*rate+Rate-1)/Rate)
	end = max(end, start+rate/100)
	peak = 0
	for c, x := range channels {
		x = Resample(x[start:min(end, len(x))], float64(rate)/Rate)
		for _, v := range x {
			peak = max(peak, v, -v)
		}
		channels[c] = x
	}
	g := float32(min(1/loudness(channels), 4/float64(peak))) // no louder than +12 dB
	for _, x := range channels {
		for part := range gentle.Pieces(x) {
			for i := range part {
				part[i] *= g
			}
		}
	}
	return channels, nil
}

// loudness returns the gain of an impulse response on noise from 80 Hz to
// 5 kHz falling by 1.5 dB an octave, about the spectrum of a guitar, so that
// cabinets play a guitar about as loud as each other and as the guitar
// alone. On all the energy, as on white noise, a dark cabinet would come out
// louder than a bright one, and on pink noise quieter. Each side of four
// channels gets two of them.
func loudness(channels [][]float32) float64 {
	const n = 8192
	fft, frame, spectrum := NewFFT(n), make([]float32, n), make([]float32, n)
	var power float64
	for _, x := range channels {
		for ; len(x) > 0; x = x[min(n, len(x)):] {
			clear(frame)
			copy(frame, x)
			fft.Forward(spectrum, frame)
			var weight, sum float64
			for k := 80 * n / Rate; k <= 5000*n/Rate; k++ {
				re, im := place(k)
				w := 1 / math.Sqrt(float64(k))
				sum += w * (float64(spectrum[re])*float64(spectrum[re]) + float64(spectrum[im])*float64(spectrum[im]))
				weight += w
			}
			power += sum / weight
		}
	}
	return max(math.Sqrt(power/float64(min(len(channels), 2))), 1e-9)
}

// Resample reads a sound at another speed: step frames of x for each that it
// returns. It is a sinc in a Kaiser window (beta 9) with 32 zero crossings each
// side, which passes up to 0.45 of the lower rate. It is for loading files, not
// for the audio loop. https://ccrma.stanford.edu/~jos/resample/
func Resample(x []float32, step float64) []float32 {
	if step == 1 || len(x) == 0 {
		return gentle.Clone(x)
	}
	const zeros, beta = 32, 9.0
	cut := 0.9 * min(1, 1/step) // of half the rate of x
	half := zeros / cut
	taps := (2*int(math.Ceil(half)) + 3) &^ 3
	// the phases that a simple ratio needs, or many to go between
	phases := 512
	for n := 1; n < 512; n++ {
		if t := step * float64(n); math.Abs(t-math.Round(t)) < 1e-9 {
			phases = n
			break
		}
	}
	table := make([]float32, (phases+1)*taps)
	norm := bessel(beta)
	for p := range phases + 1 {
		for k := range taps {
			d := float64(k-taps/2+1) - float64(p)/float64(phases)
			if math.Abs(d) >= half {
				continue
			}
			sinc := cut
			if d != 0 {
				sinc = math.Sin(math.Pi*cut*d) / (math.Pi * d)
			}
			table[p*taps+k] = float32(sinc * bessel(beta*math.Sqrt(1-d*d/half/half)) / norm)
		}
	}
	padded := gentle.Make[float32](len(x) + 2*taps)
	copy(padded[taps:], x)
	y := gentle.Make[float32](int(float64(len(x)) / step))
	for n := range y {
		t := float64(n) * step
		i := int(t)
		phase := (t - float64(i)) * float64(phases)
		p := int(phase)
		from, h := &padded[taps+i-taps/2+1], table[p*taps:]
		y[n] = dot(from, &h[0], taps)
		if f := float32(phase - float64(p)); f > 1e-4 {
			y[n] += f * (dot(from, &h[taps], taps) - y[n])
		}
	}
	return y
}

// bessel is the modified Bessel function of the first kind, of order 0.
func bessel(x float64) float64 {
	s, t := 1.0, 1.0
	for k := 1; t > 1e-9*s; k++ {
		t *= x / (2 * float64(k))
		s += t * t
	}
	return s
}

// MinimumPhase returns the response of the same spectrum whose energy comes as
// early as it can, by way of its cepstrum (Oppenheim and Schafer,
// "Discrete-Time Signal Processing", 13).
func MinimumPhase(h []float32) []float32 {
	n := 4096
	for n < 8*len(h) && n < 1<<20 {
		n *= 2
	}
	fft, x, s := NewFFT(n), gentle.Make[float32](n), gentle.Make[float32](n)
	copy(x, h)
	fft.Forward(s, x)
	var most float32
	for k := 1; k < n/2; k++ {
		re, im := place(k)
		s[re], s[im] = s[re]*s[re]+s[im]*s[im], 0
		most = max(most, s[re])
	}
	s[0], s[4] = s[0]*s[0], s[4]*s[4]
	log := func(v float32) float32 {
		return 0.5 * float32(math.Log(float64(max(v, most*1e-12, 1e-30)))) / float32(n)
	}
	top := log(s[4])
	for k := 1; k < n/2; k++ {
		re, _ := place(k)
		s[re] = log(s[re])
	}
	s[0], s[4] = log(s[0]), top
	fft.Inverse(x, s)
	for i := 1; i < n/2; i++ {
		x[i] *= 2
	}
	clear(x[n/2+1:])
	fft.Forward(s, x)
	s[0], s[4] = float32(math.Exp(float64(s[0]))/float64(n)), float32(math.Exp(float64(s[4]))/float64(n))
	for k := 1; k < n/2; k++ {
		re, im := place(k)
		size := math.Exp(float64(s[re])) / float64(n)
		sin, cos := math.Sincos(float64(s[im]))
		s[re], s[im] = float32(size*cos), float32(size*sin)
	}
	fft.Inverse(x, s)
	return x[:len(h)]
}
