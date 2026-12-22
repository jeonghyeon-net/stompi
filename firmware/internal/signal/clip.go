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

// Curve returns what the curve makes of a sample, without the anti-aliasing.
func (c *SoftClip) Curve(sample float32) float32 {
	if sample < 0 {
		return c.Down * Tanh(sample/c.Down)
	}
	return c.Up * Tanh(sample/c.Up)
}

// Process takes the mean by Simpson's rule.
func (c *SoftClip) Process(sample float32) float32 {
	now := c.Curve(sample)
	mean := (c.was + 4*c.Curve(0.5*(c.last+sample)) + now) * (1.0 / 6)
	c.last, c.was = sample, now
	return mean
}

// Rectifier returns the size of a frame, which doubles the pitch of a note.
type Rectifier struct{ last float32 }

func (c *Rectifier) Process(sample float32) float32 {
	from := c.last
	c.last = sample
	if from*sample >= 0 {
		return 0.5 * max(from+sample, -from-sample)
	}
	way := sample - from
	return 0.5 * (sample*sample + from*from) / max(way, -way)
}
