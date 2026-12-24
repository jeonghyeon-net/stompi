package effect

import (
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Where the clock of a chip goes to and fro across the rate, the chip is read in two ways: nobody
// hears where one takes over from the other.
func TestClockCrossesTheRate(t *testing.T) {
	kind := Find("analog")
	knobs := kind.Defaults()
	knobs[kind.index("time")], knobs[kind.index("depth")] = 85.3, 100
	staysClean(t, kind, knobs)
}

// staysClean wants a low sine to come out of either jack without a click while nobody turns a
// knob: all that is above 2.5 kHz stays 60 dB below the loudest.
func staysClean(t *testing.T, kind *Kind, knobs []float32) {
	t.Run(kind.Name, func(t *testing.T) {
		t.Parallel()
		for _, frequency := range []float64{110, 330} {
			left := sine(frequency, 0.12, 12*Rate)
			right := slices.Clone(left)
			if !send(&Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, knobs)}}, left, right, Frames, nil) {
				right = left
			}
			for side, samples := range [][]float32{left, right} {
				if high := clicksIn(samples); high > -60 {
					t.Errorf("side %d at %.0f Hz: %.1f dB above 2.5 kHz", side, frequency, high)
				}
			}
		}
	})
}

// clicksIn is the loudest above 2.5 kHz against the loudest of all, in dB, from the second second on.
func clicksIn(samples []float32) float64 {
	high := slices.Clone(samples)
	var sections [4]signal.Section
	for i := range sections {
		sections[i].Set(signal.HighPass.At(2500, []float32{0.51, 0.6, 0.9, 2.56}[i], 0))
	}
	signal.Filter(high, &sections[0], &sections[1], &sections[2], &sections[3])
	return 20 * math.Log10(peak(high[Rate:])/peak(samples[Rate:])+1e-9)
}
