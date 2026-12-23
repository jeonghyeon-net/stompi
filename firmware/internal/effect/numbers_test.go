package effect

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// These tests hold the numbers beside the knobs to what is measured.

// odd are the knobs whose number is true of something else than what these tests measure.
var odd = map[string]string{
	"crystals.low":       "cuts before the octave up",
	"crystals.high":      "cuts before the octave up",
	"crystals.time":      "a grain comes backwards after its time",
	"raindrops.time":     "the drops fall by chance",
	"reverse.time":       "what is played backwards ends with its start",
	"multi-tap.time":     "the last of its taps",
	"drum-echo.time":     "the farthest of its heads",
	"oil-can.time":       "a whole turn of its can, with the heads on the way",
	"tape-loop.time":     "how long the loop is",
	"stutter.time":       "how long the piece is that it says again",
	"cloud-reverb.decay": "its grains are longer than a short tail",
}

// still are the knobs that move the sound or add to it, and where they do not.
var still = map[string]float32{"feedback": 0, "depth": 0, "wow": 0, "flutter": 0, "drive": 0, "spread": 0, "modulation": 0, "damping": 0,
	"drops": 0, "duck": 0, "splash": 0, "rate": 24000, "sync": 0, "mix": 100}

func stillWith(kind *Kind, name string, value float32) func(int, []float32) {
	return func(_ int, knobs []float32) {
		for i, parameter := range kind.Parameters {
			if v, found := still[parameter.Name]; found {
				knobs[i] = min(max(v, parameter.Min), parameter.Max)
			}
		}
		knobs[kind.index(name)] = value
	}
}

// third returns how loud a sound is in the third of an octave around a frequency, in dB.
func third(samples []float32, frequency float64) float64 {
	const size = 8192
	transform := signal.NewTransform(size)
	spectrum, frame := make([]float32, size), make([]float32, size)
	power := 1e-12
	for from := size; from+size <= len(samples); from += size / 2 {
		for i := range frame {
			frame[i] = samples[from+i] * float32(0.5-0.5*math.Cos(2*math.Pi*float64(i)/size))
		}
		transform.Forward(spectrum, frame)
		for k := int(frequency / 1.12 * size / Rate); k <= int(frequency*1.12*size/Rate)+1; k++ {
			real := k&^3<<1 | k&3
			power += float64(spectrum[real]*spectrum[real] + spectrum[real+4]*spectrum[real+4])
		}
	}
	return 10 * math.Log10(power)
}

func hiss(level float64, frames int) []float32 {
	random := rand.New(rand.NewPCG(1, 2))
	samples := make([]float32, frames)
	for i := range samples {
		samples[i] = float32(random.NormFloat64() * level)
	}
	return samples
}

// A cut takes away what is beyond its number, and leaves what is well on this side of it.
func TestCutsAreAtTheirNumber(t *testing.T) {
	hiss := hiss(0.03, 5*Rate)
	for _, kind := range Kinds() {
		for _, parameter := range kind.Parameters {
			low := parameter.Title == "Low cut"
			if !low && parameter.Title != "High cut" || parameter.Unit != "Hz" || kind.Files != "" || odd[kind.Name+"."+parameter.Name] != "" {
				continue
			}
			t.Run(kind.Name+" "+parameter.Name, func(t *testing.T) {
				t.Parallel()
				open, away := parameter.Max, 2.0
				if low {
					open, away = parameter.Min, 0.5
				}
				number := math.Sqrt(float64(parameter.Min * parameter.Max))
				free := play(kind.New(), kind, hiss, stillWith(kind, parameter.Name, open))
				cut := play(kind.New(), kind, hiss, stillWith(kind, parameter.Name, float32(number)))
				change := func(frequency float64) float64 { return third(cut, frequency) - third(free, frequency) }
				passed := change(number / away / away)
				at, beyond := change(number)-passed, change(number*away)-passed
				if at > -1 || at < -9 || beyond > at-2 {
					t.Errorf("%.0f Hz: %.1f dB there and %.1f dB an octave on", number, at, beyond)
				}
			})
		}
	}
}

// onset is when a sound begins, in ms: when it first is as loud as a part of its peak.
func onset(samples []float32, part float64) float64 {
	top := math.Abs(float64(samples[loudestFrame(samples, 0)]))
	for i, v := range samples {
		if math.Abs(float64(v)) > part*top {
			return float64(i) * 1000 / Rate
		}
	}
	return 0
}

func TestEchoesComeAtTheirNumber(t *testing.T) {
	for _, kind := range Kinds() {
		if kind.Group != "delay" || knobIndex(kind, "time") < 0 || odd[kind.Name+".time"] != "" {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			for _, milliseconds := range []float32{100, 350, 900} {
				in := make([]float32, 2*Rate)
				in[Rate/2] = 0.5
				out := play(kind.New(), kind, in, stillWith(kind, "time", milliseconds))
				if late := onset(out[Rate/2+Rate/100:], 0.1) + 10 - float64(milliseconds); math.Abs(late) > 8 {
					t.Errorf("at %v ms it is %.1f ms late", milliseconds, late)
				}
			}
		})
	}
}

func TestTailsWaitForTheirNumber(t *testing.T) {
	in := make([]float32, 2*Rate)
	copy(in, hiss(0.03, Rate/50))
	for _, kind := range Kinds() {
		if knobIndex(kind, "pre-delay") < 0 || kind.Files != "" {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			starts := func(milliseconds float32) float64 {
				return onset(play(kind.New(), kind, in, stillWith(kind, "pre-delay", milliseconds)), 0.02)
			}
			first := starts(0)
			for _, milliseconds := range []float32{100, 350} {
				if late := starts(milliseconds) - first; math.Abs(late-float64(milliseconds)) > 25 {
					t.Errorf("at %v ms it comes %.1f ms later", milliseconds, late)
				}
			}
		})
	}
}
