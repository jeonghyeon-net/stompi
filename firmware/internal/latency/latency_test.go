package latency

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The converters of the Pisound hiss at -110 dBFS, and hum comes on top. The
// noise must be found through a cable at once, and in a minute when only a
// hundred-thousandth of it gets across.
func TestMeter(t *testing.T) {
	const late, block = 107, 32
	for _, test := range []struct {
		play, across, seconds float64
		found                 bool
	}{{-60, 0, 1, true}, {-60, -80, 60, true}, {-50, -100, 60, true}, {-50, -160, 10, false}} {
		random := rand.New(rand.NewPCG(1, 2))
		meter := New(test.play)
		line := make([]float64, late) // what is on its way
		frames := make([]int32, 2*block)
		gain := math.Pow(10, test.across/20)
		for n := range int(test.seconds * 48000 / block) {
			for i := range block {
				at := n*block + i
				value := gain*line[at%late] + math.MaxInt32*(3.2e-6*random.NormFloat64()+1e-4*math.Sin(2*math.Pi*60*float64(at)/48000))
				frames[2*i], frames[2*i+1] = int32(value)&^0xff, 0
			}
			meter.Run(frames)
			for i := range block {
				line[(n*block+i)%late] = float64(frames[2*i])
			}
		}
		result := meter.Result()
		t.Logf("%.0f dBFS through %.0f dB for %.0f s: %+v", test.play, test.across, test.seconds, result)
		if found := result.Clear > 6; found != test.found || found && (result.Frames != late || math.Abs(result.Decibels-test.across) > 2) {
			t.Errorf("%.0f dBFS through %.0f dB: %+v", test.play, test.across, result)
		}
	}
}

// Without any noise, as from a converter that does not work, nothing is found.
func TestMeterOfSilence(t *testing.T) {
	meter := New(-40)
	for range 1000 {
		meter.Run(make([]int32, 64))
	}
	if result := meter.Result(); result.Clear != 0 {
		t.Errorf("found %+v", result)
	}
}
