//go:build tamago

// Package pisound drives the Pisound of Blokas: its converters, which play
// over I2S, the microcontroller behind its MIDI ports and its lights, which
// speaks SPI, and its button.
package pisound

import "github.com/jeonghyeon-net/go-raspi5/gpio"

// The pins of the Pisound, by GPIO number. SPI0 with chip select 0 (GPIO 8 to
// 11) leads to the microcontroller and I2S (GPIO 18 to 21) to the converters.
const (
	pinADCReset             = 12 // low resets the ADC, a PCM1804
	pinOversampling0        = 13 // with OSR1 and OSR2, the rate the ADC makes
	pinOversampling1        = 26
	pinOversampling2        = 16
	pinButton               = 17 // low while pressed
	pinMicrocontrollerReset = 24 // low resets the microcontroller
	pinData                 = 25 // high while the microcontroller has MIDI to give
)

// output makes a pin an output at a level, without a glitch on the way.
func output(number int, high bool) (*gpio.Pin, error) {
	pin, err := gpio.Open(number)
	if err != nil {
		return nil, err
	}
	pin.Set(high)
	pin.Output()
	return pin, nil
}
