//go:build tamago

package pisound

import (
	"fmt"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/i2s"
)

// oversampling is how the converter is told the rate, by three pins that it
// reads while it is held in reset. The ADC is the master of the clocks, so the
// Pi follows.
var oversampling = map[int][3]bool{
	48000:  {true, false, false},
	96000:  {true, false, true},
	192000: {true, true, true},
}

// OpenAudio starts the converters at a rate of 48000, 96000 or 192000 frames
// a second and returns their stream, in blocks of block frames: I2S, 64 bit
// clocks a frame, left first, each sample in the high 24 bits of an int32. A
// guitar cable only reaches the left channel. The stream starts even without
// the Pisound, but then Read fails.
func OpenAudio(rate, block int) (*i2s.Stream, error) {
	levels, ok := oversampling[rate]
	if !ok {
		return nil, fmt.Errorf("pisound: no rate %d", rate)
	}
	reset, err := output(pinADCReset, false)
	if err != nil {
		return nil, err
	}
	for i, n := range [...]int{pinOversampling0, pinOversampling1, pinOversampling2} {
		if _, err := output(n, levels[i]); err != nil {
			return nil, err
		}
	}
	time.Sleep(time.Microsecond) // 40 ns would do
	reset.Set(true)
	// The ADC leaves the reset within a frame and then sends silence for
	// 1116 frames, until its filters are full.
	time.Sleep(time.Duration(1117 * int64(time.Second) / int64(rate)))
	return i2s.Open(i2s.Config{Rate: rate, Block: block, Slave: true})
}
