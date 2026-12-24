// Package circuit holds the devices of analog circuits that need more than an equation.
package circuit

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// Photocell tells how a resistor that conducts in light behaves. The brighter it
// was, the faster it follows, so that it darkens quickly at first and then
// ever more slowly. A small part of it is slow at any brightness.
type Photocell struct {
	Law        func(light float32) float32 // the conductance that it settles at
	Middle     float32                     // the conductance at which the next two hold
	Rise, Fall float32                     // seconds to 63%
	Bend       float32                     // power of the conductance that hastens both
	Share      float32                     // of the slow part
	SlowRise   float32                     // seconds
	SlowFall   float32
}

// Cell is a photocell at work, in steps of a frame.
type Cell struct {
	law                [lawSteps*lawOctaves + 2]float32
	rise, fall, bend   float32
	inverse            float32
	share              float32
	slowRise, slowFall float32
	quick, slow, moved float32
}

// The law is kept in steps of an eighth of an octave of light, from 2^-24 to 2^24.
const (
	lawSteps   = 8
	lawOctaves = 48
)

// NewCell makes a cell that has long been dark.
func NewCell(rate float32, cell Photocell) *Cell {
	c := &Cell{
		rise: 1 / (cell.Rise * rate), fall: 1 / (cell.Fall * rate), bend: cell.Bend, inverse: 1 / cell.Middle, share: cell.Share,
		slowRise: settled(1 / (cell.SlowRise * rate)), slowFall: settled(1 / (cell.SlowFall * rate)),
	}
	for i := range c.law {
		c.law[i] = cell.Law(signal.Exp2(float32(i)/lawSteps - lawOctaves/2))
	}
	c.law[0] = cell.Law(0)
	c.slow = c.law[0] * c.share
	c.quick = c.law[0] - c.slow
	return c
}

// settled returns which part of the way is gone after x time constants, to 2% up to 3 of them.
func settled(x float32) float32 {
	x = min(x, 3)
	return x / (1 + x*(0.5+x*(1.0/12)))
}

// Next returns the conductance after a frame in a light.
func (c *Cell) Next(light float32) float32 {
	if !(light > 0) { // nor is NaN
		light = 0
	}
	place := min(max((signal.Log2(light)+lawOctaves/2)*lawSteps, 0), lawSteps*lawOctaves)
	i := int(place)
	wanted := c.law[i] + (place-float32(i))*(c.law[i+1]-c.law[i])

	slow := wanted * c.share
	quick := wanted - slow
	// the speed is that of the middle of the frame, which the last one tells
	now := (c.quick + 0.5*c.moved) * c.inverse
	speed, near := c.fall, now*now
	if quick > c.quick {
		speed, near = c.rise, now*quick*c.inverse
	}
	c.moved = (quick - c.quick) * settled(speed*signal.Exp2(0.5*c.bend*signal.Log2(near)))
	c.quick += c.moved
	if slow > c.slow {
		c.slow += (slow - c.slow) * c.slowRise
	} else {
		c.slow += (slow - c.slow) * c.slowFall
	}
	return c.quick + c.slow
}

// Lamp is a filament. At 1 V, whatever a volt is to the user, it settles at a
// heat of 1 and a light of 1.
type Lamp struct {
	speed, color, heat float32
}

// NewLamp makes a cold lamp. It takes so many seconds to get rid of its heat at
// 1 V. The color is how many times more its light changes than its heat, 10
// for what a cell sees of a bulb.
func NewLamp(rate, seconds, color float32) *Lamp {
	return &Lamp{speed: 1 / (seconds * rate), color: color * 1.442695, heat: coldest}
}

const coldest = 0.12 // the temperature of a room, where the filament burns at 2400 K

// Next returns the light after a frame at a voltage.
func (l *Lamp) Next(volts float32) float32 {
	if !(volts > 0) { // nor is NaN
		volts = 0
	}
	volts = min(volts, 10)
	square := l.heat * l.heat
	// tungsten resists as the heat to the power of 1.2 and loses it as that of 4
	l.heat = max(l.heat+l.speed*(volts*volts*signal.Exp2(-1.2*signal.Log2(l.heat))-square*square), coldest)
	return signal.Exp2(l.color * (1 - 1/l.heat))
}

// Divide returns what is left of a voltage behind a resistor and a cell to
// ground, which conducts load times as well as the resistor at 1 V, and the better
// the higher its voltage is: its current is the voltage to the power of bend.
func Divide(volts, load, bend float32) float32 {
	size := max(volts, -volts)
	if !(size > 1e-6 && load > 1e-6) {
		return volts
	}
	// Newton in the logarithm, where the curve is nearly straight
	whole, steep := signal.Log2(size), signal.Log2(load)
	left := min(whole, (whole-steep)/bend)
	for range 3 {
		through, drawn := signal.Exp2(left), signal.Exp2(steep+bend*left)
		sum := through + drawn
		left -= (signal.Log2(sum) - whole) * sum / (through + bend*drawn)
	}
	left = signal.Exp2(left)
	if volts < 0 {
		return -left
	}
	return left
}
