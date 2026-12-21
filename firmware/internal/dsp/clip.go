package dsp

import "math"

// The clippers here make fewer harmonics above half the rate than their
// curves do, by first-order antiderivative anti-aliasing: each returns the
// mean of its curve over the line from the last frame to this one, the
// difference of the curve's antiderivative over the difference of the
// frames. Parker, Zavalishin and Le Bivic, "Reducing the aliasing of
// nonlinear waveshaping using continuous-time convolution" (DAFx-16). It
// delays by half a frame. The sums run in float64, since a difference of
// antiderivatives over a small step loses the digits of a float32.

// tiny is the step below which the mean is taken at the middle instead.
const tiny = 1e-5

// SoftClip bends towards Up above and towards -Down below, as tanh does: a
// pair of diodes, which differ when Up and Down do. Its zero value is not
// ready: call Knees first.
type SoftClip struct {
	up, down float64
	x1, f1   float64
}

// Knees sets the levels it bends towards. It may change while it runs.
func (c *SoftClip) Knees(up, down float32) {
	c.up, c.down = float64(up), float64(down)
	c.f1 = c.integral(c.x1)
}

func (c *SoftClip) curve(x float64) float64 {
	if x >= 0 {
		return c.up * math.Tanh(x/c.up)
	}
	return c.down * math.Tanh(x/c.down)
}

// integral of k tanh(x/k) is k² log cosh(x/k), written so that it does not
// overflow.
func (c *SoftClip) integral(x float64) float64 {
	k := c.up
	if x < 0 {
		k = c.down
	}
	u := math.Abs(x / k)
	return k * k * (u + math.Log1p(math.Exp(-2*u)) - math.Ln2)
}

// Curve returns the curve at x, without the anti-aliasing.
func (c *SoftClip) Curve(x float32) float32 { return float32(c.curve(float64(x))) }

func (c *SoftClip) Process(x float32) float32 {
	v := float64(x)
	f := c.integral(v)
	var y float64
	if d := v - c.x1; math.Abs(d) > tiny {
		y = (f - c.f1) / d
	} else {
		y = c.curve(0.5 * (v + c.x1))
	}
	c.x1, c.f1 = v, f
	return float32(y)
}

func (c *SoftClip) Reset() { c.x1, c.f1 = 0, 0 }

// HardClip clips at 1 and -1, as an amplifier does at its rails.
type HardClip struct{ x1, f1 float64 }

func hard(x float64) float64 { return min(max(x, -1), 1) }

func (c *HardClip) Process(x float32) float32 {
	v := float64(x)
	f := 0.5 * v * v
	if a := math.Abs(v); a > 1 {
		f = a - 0.5
	}
	var y float64
	if d := v - c.x1; math.Abs(d) > tiny {
		y = (f - c.f1) / d
	} else {
		y = hard(0.5 * (v + c.x1))
	}
	c.x1, c.f1 = v, f
	return float32(y)
}

func (c *HardClip) Reset() { c.x1, c.f1 = 0, 0 }

// Rectifier returns the size of a frame, which doubles the pitch of a note.
type Rectifier struct{ x1, f1 float64 }

func (c *Rectifier) Process(x float32) float32 {
	v := float64(x)
	f := 0.5 * v * math.Abs(v)
	var y float64
	if d := v - c.x1; math.Abs(d) > tiny {
		y = (f - c.f1) / d
	} else {
		y = math.Abs(0.5 * (v + c.x1))
	}
	c.x1, c.f1 = v, f
	return float32(y)
}

func (c *Rectifier) Reset() { c.x1, c.f1 = 0, 0 }
