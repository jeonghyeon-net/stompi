package signal

import "math"

// The shapers here run on what Quad makes, once more at twice its rate: each
// takes the mean of its curve over the way from one frame to the point
// halfway to the next, and from there to the next, as the clippers in clip.go
// do, and brings the two rates together with weights of 1, 2 and 1, which are
// silent just where harmonics would fold back into the guitar's band. The
// curves are chosen so that their means need no difference of large numbers,
// and so no float64, no logarithm and no branch for small steps.

// halfway brings the means over the two halves of a step to one frame.
type halfway struct{ was, last float32 }

func (h *halfway) join(first, second float32) float32 {
	mean := 0.25 * (h.last + first + first + second)
	h.last = second
	return mean
}

// Bend is the soft x/√(1+x²), which goes towards 1 and -1. Its integral is
// √(1+x²), and the mean from a to b comes to (a+b)/(√(1+a²)+√(1+b²)).
type Bend struct {
	halfway         //nolint:unused // the kernel keeps both
	root    float32 //nolint:unused
}

// Process bends a block at four times the rate.
func (b *Bend) Process(frames []float32) { bend(&frames[0], len(frames)/4, b) }

// Half is Bend for what is above 0, and lets nothing below it through.
type Half struct {
	halfway         //nolint:unused // the kernel keeps both
	root    float32 //nolint:unused
}

func (c *Half) Process(frames []float32) {
	halves, was, root := c.halfway, c.was, c.root
	for i, to := range frames {
		middle := 0.5 * (was + to)
		r1, r2 := Root(max(middle, 0)), Root(max(to, 0))
		frames[i] = halves.join(2*above(was, middle)/(root+r1), 2*above(middle, to)/(r1+r2))
		was, root = to, r2
	}
	halves.was = was
	c.halfway, c.root = halves, root
}

// Root returns √(1+x²).
func Root(x float32) float32 { return float32(math.Sqrt(float64(1 + x*x))) }

// Bent returns the curve of Bend at x.
func Bent(x float32) float32 { return x / Root(x) }

// Clip is straight up to 1 and -1, and flat beyond.
type Clip struct {
	halfway //nolint:unused // the kernel keeps it
}

// Process clips a block at four times the rate.
func (c *Clip) Process(frames []float32) { clip(&frames[0], len(frames)/4, c) }

// These are in shape_arm64.s.

//go:noescape
func bend(frames *float32, fours int, state *Bend)

//go:noescape
func clip(frames *float32, fours int, state *Clip)

// above is the mean of the part above 0 of the way from a to b.
func above(a, b float32) float32 {
	if a <= 0 && b <= 0 {
		return 0
	}
	if a >= 0 && b >= 0 {
		return 0.5 * (a + b)
	}
	most := max(a, b)
	return 0.5 * most * most / (most - min(a, b))
}

// Rectify folds what is below 0 up, by an amount from 0, not at all, to 1,
// which glides.
type Rectify struct {
	halfway
	amount Smooth
}

func (r *Rectify) Process(frames []float32, amount float32) {
	halves, was, now := r.halfway, r.was, r.amount
	for i, to := range frames {
		middle := 0.5 * (was + to)
		more := 2 * now.Next(amount)
		first, second := 0.5*(was+middle)+more*above(-was, -middle), 0.5*(middle+to)+more*above(-middle, -to)
		frames[i] = halves.join(first, second)
		was = to
	}
	halves.was = was
	r.halfway, r.amount = halves, now
}

// Fold is a sine, which folds a wave back at 1 and -1, and again and again the
// louder it is. The mean from a to b is the sine halfway times sin(d)/d of
// half the step.
type Fold struct{ halfway }

func (f *Fold) Process(frames []float32) {
	halves, was := f.halfway, f.was
	for i, to := range frames {
		quarter := 0.25 * (to - was)
		part := sinc(quarter)
		frames[i] = halves.join(part*Sin(was+quarter), part*Sin(to-quarter))
		was = to
	}
	halves.was = was
	f.halfway = halves
}

func sinc(angle float32) float32 {
	if d2 := angle * angle; d2 < 1 {
		return 1 - d2*(1.0/6-d2*(1.0/120-d2*(1.0/5040)))
	}
	return Sin(angle) / angle
}

// Sin is the sine of an angle, to 0.0002.
func Sin(x float32) float32 {
	turn := x * (1 / math.Pi)
	turns := float32(math.Floor(float64(turn + 0.5)))
	x = (turn - turns) * math.Pi
	x2 := x * x
	sine := x * (1 - x2*(1.0/6-x2*(1.0/120-x2*(1.0/5040))))
	if int32(turns)&1 != 0 {
		return -sine
	}
	return sine
}
