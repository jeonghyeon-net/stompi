//go:build tamago

package pisound

import "github.com/jeonghyeon-net/go-raspi5/gpio"

// Button is the button on the Pisound.
type Button struct{ pin *gpio.Pin }

func OpenButton() (*Button, error) {
	pin, err := gpio.Open(pinButton)
	if err != nil {
		return nil, err
	}
	pin.Input(gpio.PullUp)
	return &Button{pin}, nil
}

// Down reports whether the button is pressed.
func (b *Button) Down() bool { return !b.pin.Get() }
