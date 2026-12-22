package signal

// The clippers here make fewer harmonics above half the rate than their
// curves do, by first-order antiderivative anti-aliasing: each returns the
// mean of its curve over the line from the last frame to this one. Parker,
// Zavalishin and Le Bivic, "Reducing the aliasing of nonlinear waveshaping
// using continuous-time convolution" (DAFx-16). It delays by half a frame.

// SoftClip bends towards Up above and towards -Down below, as tanh does: a
// pair of diodes, which differ when Up and Down do.
type SoftClip struct {
	Up, Down  float32
	last, was float32 // the last frame, and the curve there
}

// Curve returns the curve at x, without the anti-aliasing.
func (c *SoftClip) Curve(x float32) float32 {
	if x < 0 {
		return c.Down * Tanh(x/c.Down)
	}
	return c.Up * Tanh(x/c.Up)
}

// Process takes the mean by Simpson's rule.
func (c *SoftClip) Process(x float32) float32 {
	now := c.Curve(x)
	mean := (c.was + 4*c.Curve(0.5*(c.last+x)) + now) * (1.0 / 6)
	c.last, c.was = x, now
	return mean
}

// Rectifier returns the size of a frame, which doubles the pitch of a note.
type Rectifier struct{ last float32 }

func (c *Rectifier) Process(x float32) float32 {
	from := c.last
	c.last = x
	if from*x >= 0 {
		return 0.5 * max(from+x, -from-x)
	}
	way := x - from
	return 0.5 * (x*x + from*from) / max(way, -way)
}
