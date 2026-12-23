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
	peaks := make([]float32, len(channels))
	for c, samples := range channels {
		for part := range gentle.Pieces(samples) {
			for _, v := range part {
				peaks[c] = max(peaks[c], v, -v)
			}
		}
	}
	peak := slices.Max(peaks)
	if peak < 1e-20 {
		return nil, errors.New("this impulse response is silent")
	}
	if len(channels) == 2 && min(peaks[0], peaks[1]) < peak/1000 { // one side of a stereo file was left empty
		channels = channels[slices.Index(peaks, peak):][:1]
	}
	for _, samples := range channels {
		for part := range gentle.Pieces(samples) {
			for i := range part {
				part[i] /= peak // which may be anything in floating point
			}
		}
	}
	peak = 1
	start, end := math.MaxInt, 0
	for _, samples := range channels {
		// from 4 frames at the rate before it rises above -60 dB, which keeps
		// its attack and phase
		start = min(start, slices.IndexFunc(samples, func(value float32) bool { return value > peak/1000 || value < -peak/1000 })&math.MaxInt)
		// to the last 10 ms above -100 dB, below the noise of 16 bits: the lows of a
		// cabinet die away slowly
		const noise = 1e-5
		stretch := rate / 100
		for at := (len(samples) - 1) / stretch * stretch; at > end; at -= stretch {
			var power float64
			part := samples[at:min(at+stretch, len(samples))]
			for _, v := range part {
				power += float64(v) * float64(v)
			}
			if math.Sqrt(power/float64(len(part))) > noise*float64(peak) {
				end = at + stretch
			}
		}
	}
	end = max(end, start+rate/100)
	lead := (4*rate + Rate - 1) / Rate
	var before []float32 // silence, for what another rate makes of a sudden start
	if rate != Rate {
		before = make([]float32, max(lead-start, 0))
	}
	start = max(0, start-lead)
	peak = 0
	for c, samples := range channels {
		if samples = samples[start:min(end, len(samples))]; len(before) > 0 {
			samples = slices.Concat(before, samples)
		}
		samples = Resample(samples, float64(rate)/Rate)
		for _, v := range samples {
			peak = max(peak, v, -v)
		}
		channels[c] = samples
	}
	g := float32(min(1/loudness(channels), 4/float64(peak))) // no louder than +12 dB
	for _, samples := range channels {
		for part := range gentle.Pieces(samples) {
			for i := range part {
				part[i] *= g
			}
		}
	}
	return channels, nil
}

// loudness returns the gain of an impulse response on noise from 75 Hz to
// 12 kHz falling by 4.5 dB an octave, so that cabinets play a guitar about as
// loud as each other and as the guitar alone. Of the slopes that is the one with
// which 960 real cabinets came out most alike, by ITU-R BS.1770, on a guitar and
// on a clean, a crunching and a distorted amp: within 0.7 to 1.5 dB, by the
// standard deviation. Each side of four channels gets two of them.
func loudness(channels [][]float32) float64 {
	const size = 8192
	transform, frame, spectrum := NewTransform(size), make([]float32, size), make([]float32, size)
	var power float64
	for _, samples := range channels {
		for ; len(samples) > 0; samples = samples[min(size, len(samples)):] {
			clear(frame)
			copy(frame, samples)
			transform.Forward(spectrum, frame)
			var weight, sum float64
			for k := 75 * size / Rate; k <= 12000*size/Rate; k++ {
				real, imaginary := place(k)
				w := math.Pow(float64(k), -1.5)
				sum += w * (float64(spectrum[real])*float64(spectrum[real]) + float64(spectrum[imaginary])*float64(spectrum[imaginary]))
				weight += w
			}
			power += sum / weight
		}
	}
	return max(math.Sqrt(power/float64(min(len(channels), 2))), 1e-9)
}

// Resample reads a sound at another speed: step samples for each that it
// returns. It is a sinc in a Kaiser window (beta 9) with 80 zero crossings each
// side, which passes up to 0.465 of the lower rate, 20.5 kHz of 44.1. It is for loading files, not
// for the audio loop. https://ccrma.stanford.edu/~jos/resample/
func Resample(samples []float32, step float64) []float32 {
	if step == 1 || len(samples) == 0 {
		return gentle.Clone(samples)
	}
	const zeros, beta = 80, 9.0
	cut := 0.965 * min(1, 1/step) // of half the rate of the samples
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
			distance := float64(k-taps/2+1) - float64(p)/float64(phases)
			if math.Abs(distance) >= half {
				continue
			}
			sinc := cut
			if distance != 0 {
				sinc = math.Sin(math.Pi*cut*distance) / (math.Pi * distance)
			}
			table[p*taps+k] = float32(sinc * bessel(beta*math.Sqrt(1-distance*distance/half/half)) / norm)
		}
	}
	edge := make([]float32, taps) // where the filter reaches over an end of the samples
	output, n := gentle.Make[float32](int(float64(len(samples))/step)), 0
	for part := range gentle.Pieces(output) {
		for i := range part {
			t := float64(n) * step
			at := int(t) - taps/2 + 1
			phase := (t - float64(int(t))) * float64(phases)
			p := int(phase)
			from, response := &edge[0], table[p*taps:]
			if at >= 0 && at+taps <= len(samples) {
				from = &samples[at]
			} else {
				clear(edge)
				copy(edge[max(-at, 0):], samples[min(max(at, 0), len(samples)):])
			}
			part[i] = dot(from, &response[0], taps)
			if f := float32(phase - float64(p)); f > 1e-4 {
				part[i] += f * (dot(from, &response[taps], taps) - part[i])
			}
			n++
		}
	}
	return output
}

// bessel is the modified Bessel function of the first kind, of order 0.
func bessel(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; term > 1e-9*sum; k++ {
		term *= x / (2 * float64(k))
		sum += term * term
	}
	return sum
}

// MinimumPhase returns the response of the same spectrum whose energy comes as
// early as it can, by way of its cepstrum (Oppenheim and Schafer,
// "Discrete-Time Signal Processing", 13).
func MinimumPhase(response []float32) []float32 {
	size := 4096
	for size < min(8*len(response), 1<<20) || size < min(2*len(response), 1<<21) {
		size *= 2
	}
	transform, frames, spectrum := NewTransform(size), gentle.Make[float32](size), gentle.Make[float32](size)
	copy(frames, response)
	transform.Forward(spectrum, frames)
	var most float32
	for k := 1; k < size/2; k++ {
		real, imaginary := place(k)
		spectrum[real], spectrum[imaginary] = spectrum[real]*spectrum[real]+spectrum[imaginary]*spectrum[imaginary], 0
		most = max(most, spectrum[real])
	}
	spectrum[0], spectrum[4] = spectrum[0]*spectrum[0], spectrum[4]*spectrum[4]
	log := func(value float32) float32 {
		return 0.5 * float32(math.Log(float64(max(value, most*1e-12, 1e-30)))) / float32(size)
	}
	top := log(spectrum[4])
	for k := 1; k < size/2; k++ {
		real, _ := place(k)
		spectrum[real] = log(spectrum[real])
	}
	spectrum[0], spectrum[4] = log(spectrum[0]), top
	transform.Inverse(frames, spectrum)
	for i := 1; i < size/2; i++ {
		frames[i] *= 2
	}
	clear(frames[size/2+1:])
	transform.Forward(spectrum, frames)
	spectrum[0], spectrum[4] = float32(math.Exp(float64(spectrum[0]))/float64(size)), float32(math.Exp(float64(spectrum[4]))/float64(size))
	for k := 1; k < size/2; k++ {
		real, imaginary := place(k)
		magnitude := math.Exp(float64(spectrum[real])) / float64(size)
		sine, cosine := math.Sincos(float64(spectrum[imaginary]))
		spectrum[real], spectrum[imaginary] = float32(magnitude*cosine), float32(magnitude*sine)
	}
	transform.Inverse(frames, spectrum)
	return frames[:len(response)]
}
