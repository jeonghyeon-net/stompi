package dsp

import "math"

// The shapers here run on what Quad makes, once more at twice its rate: each
// takes the mean of its curve over the way from one frame to the point
// halfway to the next, and from there to the next, as the clippers in clip.go
// do, and brings the two rates together with weights of 1, 2 and 1, which are
// silent just where harmonics would fold back into the guitar's band. The
// curves are chosen so that their means need no difference of large numbers,
// and so no float64, no logarithm and no branch for small steps.

// halfway brings the means over the two halves of a step to one frame.
type halfway struct{ x, last float32 }

func (h *halfway) join(a, b float32) float32 {
	y := 0.25 * (h.last + a + a + b)
	h.last = b
	return y
}

// Bend is the soft x/√(1+x²), which goes towards 1 and -1. Its integral is
// √(1+x²), and the mean from a to b comes to (a+b)/(√(1+a²)+√(1+b²)).
type Bend struct {
	halfway
	root float32
}

func (b *Bend) Process(v []float32) {
	h, x, root := b.halfway, b.x, b.root
	for i, to := range v {
		mid := 0.5 * (x + to)
		r1, r2 := Root(mid), Root(to)
		v[i] = h.join((x+mid)/(root+r1), (mid+to)/(r1+r2))
		x, root = to, r2
	}
	h.x = x
	b.halfway, b.root = h, root
}

// Half is Bend for what is above 0, and lets nothing below it through.
type Half struct {
	halfway
	root float32
}

func (c *Half) Process(v []float32) {
	h, x, root := c.halfway, c.x, c.root
	for i, to := range v {
		mid := 0.5 * (x + to)
		r1, r2 := Root(max(mid, 0)), Root(max(to, 0))
		v[i] = h.join(2*above(x, mid)/(root+r1), 2*above(mid, to)/(r1+r2))
		x, root = to, r2
	}
	h.x = x
	c.halfway, c.root = h, root
}

// Root returns √(1+x²).
func Root(x float32) float32 { return float32(math.Sqrt(float64(1 + x*x))) }

// Bent returns the curve of Bend at x.
func Bent(x float32) float32 { return x / Root(x) }

// Clip is straight up to 1 and -1, and flat beyond.
type Clip struct{ halfway }

func (c *Clip) Process(v []float32) {
	h, x := c.halfway, c.x
	for i, to := range v {
		mid := 0.5 * (x + to)
		v[i] = h.join(Clipped(x, mid), Clipped(mid, to))
		x = to
	}
	h.x = x
	c.halfway = h
}

// Clipped is the mean of the curve of Clip over the way from a to b.
func Clipped(a, b float32) float32 {
	if a >= 1 && b >= 1 {
		return 1
	}
	if a <= -1 && b <= -1 {
		return -1
	}
	return 0.5*(a+b) - above(a-1, b-1) + above(-1-a, -1-b)
}

// above is the mean of the part above 0 of the way from a to b.
func above(a, b float32) float32 {
	if a <= 0 && b <= 0 {
		return 0
	}
	if a >= 0 && b >= 0 {
		return 0.5 * (a + b)
	}
	p := max(a, b)
	return 0.5 * p * p / (p - min(a, b))
}

// Rectify folds what is below 0 up, by an amount from 0, not at all, to 1,
// which glides.
type Rectify struct {
	halfway
	amount Smooth
}

func (r *Rectify) Process(v []float32, amount float32) {
	h, x, now := r.halfway, r.x, r.amount
	for i, to := range v {
		mid := 0.5 * (x + to)
		more := 2 * now.Next(amount)
		a, b := 0.5*(x+mid)+more*above(-x, -mid), 0.5*(mid+to)+more*above(-mid, -to)
		v[i] = h.join(a, b)
		x = to
	}
	h.x = x
	r.halfway, r.amount = h, now
}

// Fold is a sine, which folds a wave back at 1 and -1, and again and again the
// louder it is. The mean from a to b is the sine halfway times sin(d)/d of
// half the step.
type Fold struct{ halfway }

func (f *Fold) Process(v []float32) {
	h, x := f.halfway, f.x
	for i, to := range v {
		d := 0.25 * (to - x)
		s := sinc(d)
		v[i] = h.join(s*Sin(x+d), s*Sin(to-d))
		x = to
	}
	h.x = x
	f.halfway = h
}

func sinc(d float32) float32 {
	if d2 := d * d; d2 < 1 {
		return 1 - d2*(1.0/6-d2*(1.0/120-d2*(1.0/5040)))
	}
	return Sin(d) / d
}

// Sin is the sine of an angle, to 0.0002.
func Sin(x float32) float32 {
	turn := x * (1 / math.Pi)
	n := float32(math.Floor(float64(turn + 0.5)))
	x = (turn - n) * math.Pi
	x2 := x * x
	y := x * (1 - x2*(1.0/6-x2*(1.0/120-x2*(1.0/5040))))
	if int32(n)&1 != 0 {
		return -y
	}
	return y
}
