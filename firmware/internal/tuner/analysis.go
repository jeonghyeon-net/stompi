package tuner

import "math"

// The pitch is found in three steps, after McLeod and Wyvill, "A Smarter Way
// to Find Pitch" (2005): a coarse period from the normalized square
// difference function (NSDF) of the input slowed to 6 or 3 kHz, the octave
// from candidate periods compared at the full rate, then the period itself
// from a Hann-weighted NSDF at the full rate.
const (
	rate     = 48000
	hop      = 512 // samples between analyses
	fineSize = 8192
	window   = 256 // of the coarse NSDF, at 6 or 3 kHz
	maxLag   = 128
	minHz    = 25
	maxHz    = 1500
	span     = 960  // 20 ms, the shortest sum at the full rate
	clean    = 8192 // samples that must pass after a broken one
	hold     = rate // how long the last note stays after the sound stops
)

type ring struct {
	buf []float32 // written twice, so that the latest samples are one slice
	n   int
}

func newRing(size int) ring { return ring{buf: make([]float32, 2*size)} }

func (r *ring) push(v float32) {
	s := len(r.buf) / 2
	i := r.n % s
	r.buf[i], r.buf[i+s] = v, v
	r.n++
}

// last returns the latest k samples, oldest first.
func (r *ring) last(k int) []float32 {
	s := len(r.buf) / 2
	e := (r.n-1)%s + s + 1
	return r.buf[e-k : e]
}

type reading struct {
	note             int // as in MIDI, -1 while nothing is heard
	cents, frequency float64
}

type analyzer struct {
	reference          float64
	dcX, dcY           float64
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
	fine, six, three   ring
	sixTaps            [127]float32
	threeTaps          [31]float32
	samples            int
	broken             int
	open               bool
	nsdf               [maxLag + 2]float64
	squares            [window + 1]float64
	keys               [maxLag]struct{ lag, height float64 }
	hann               []float64

	heard, fresh bool
	smooth, age  float64 // cents from 440 Hz; milliseconds on the note
	pending      int
	candidate    float64 // cents of the note that may be new
	median       [3]float64
	medians      int
	quiet        int
	now          reading
}

func newAnalyzer(reference float64) *analyzer {
	a := &analyzer{
		reference: reference,
		fine:      newRing(fineSize),
		six:       newRing(1024),
		three:     newRing(1024),
		hann:      make([]float64, 0, fineSize),
		now:       reading{note: -1},
	}
	// A Butterworth low-pass at 5 kHz takes most of the hiss and keeps the
	// third harmonic of the highest note.
	w := 2 * math.Pi * 5000 / rate
	alpha, c := math.Sin(w)/math.Sqrt2, math.Cos(w)
	a0 := 1 + alpha
	a.b0, a.b1, a.b2 = (1-c)/2/a0, (1-c)/a0, (1-c)/2/a0
	a.a1, a.a2 = -2*c/a0, (1-alpha)/a0
	lowPass(a.sixTaps[:], 2200.0/rate)
	lowPass(a.threeTaps[:], 1100.0/6000)
	return a
}

// lowPass fills taps with a Blackman-windowed sinc that cuts at cutoff, in
// cycles per sample.
func lowPass(taps []float32, cutoff float64) {
	m := float64(len(taps) - 1)
	h := make([]float64, len(taps))
	sum := 0.0
	for i := range h {
		n := float64(i) - m/2
		h[i] = 2 * cutoff
		if n != 0 {
			h[i] = math.Sin(2*math.Pi*cutoff*n) / (math.Pi * n)
		}
		h[i] *= 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/m) + 0.08*math.Cos(4*math.Pi*float64(i)/m)
		sum += h[i]
	}
	for i := range h {
		taps[i] = float32(h[i] / sum)
	}
}

func dot(taps, x []float32) float32 {
	var s float32
	for i, t := range taps {
		s += t * x[i]
	}
	return s
}

// step takes one sample and reports whether a.now is new.
func (a *analyzer) step(v float32) bool {
	x := float64(v)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		x, a.broken = 0, clean
	}
	a.broken = max(0, a.broken-1)
	y := x - a.dcX + 0.9996*a.dcY // takes out what is below 3 Hz
	a.dcX, a.dcY = x, y
	z := a.b0*y + a.b1*a.x1 + a.b2*a.x2 - a.a1*a.y1 - a.a2*a.y2
	a.x2, a.x1, a.y2, a.y1 = a.x1, y, a.y1, z
	a.fine.push(float32(z))
	if a.fine.n%8 == 0 {
		a.six.push(dot(a.sixTaps[:], a.fine.last(len(a.sixTaps))))
		if a.six.n%2 == 0 {
			a.three.push(dot(a.threeTaps[:], a.six.last(len(a.threeTaps))))
		}
	}
	a.samples++
	if a.samples%hop != 0 || a.six.n < window {
		return false
	}
	hz, ok := 0.0, a.broken == 0 && a.gate()
	if ok {
		hz, ok = a.estimate()
	}
	a.track(hz, ok)
	return true
}

// gate opens at -55 dBFS and closes at -65, so that a fading string does not
// flicker. A guitar with its volume down, or the Pisound's gain low, comes in
// near -50 dBFS, and hum stays below it.
func (a *analyzer) gate() bool {
	e := 0.0
	for _, v := range a.fine.last(2048) {
		e += float64(v) * float64(v)
	}
	level := 10 * math.Log10(e/2048+1e-20)
	a.open = level >= -55 || a.open && level >= -65
	return a.open
}

func (a *analyzer) estimate() (float64, bool) {
	lag, height := a.coarse(a.six.last(window))
	if lag == 0 || lag > 85 || height < 0.8 {
		if a.three.n < window {
			return 0, false
		}
		lag, height = a.coarse(a.three.last(window))
		lag *= 2
	}
	if lag == 0 || height < 0.8 {
		return 0, false
	}
	x := a.fine.last(fineSize)
	var periods, heights [4]float64
	top := 0.0
	for i, m := range [4]float64{1.0 / 3, 0.5, 1, 2} {
		g := lag * 8 * m
		if rate/g > maxHz*1.06 || rate/g < minHz/1.06 {
			continue
		}
		// Every candidate must be checked before anything is shown: a low
		// note with a strong second harmonic would show an octave too high.
		n := max(int(g), span)
		if n+int(g)+40 > a.fine.n {
			return 0, false
		}
		periods[i], heights[i] = climb(x, n, g, nil)
		top = max(top, heights[i])
	}
	period := 0.0
	for i, h := range heights {
		if h >= 0.9*top && h > 0 {
			if h >= 0.8 {
				period = periods[i]
			}
			break
		}
	}
	if period == 0 {
		return 0, false
	}
	// A short period is measured over k of them, at least 20 ms, and over two
	// periods of a Hann window, which keeps a decaying note from pulling it.
	k := max(1, math.Round(span/period))
	n := max(int(2*period), span)
	if n+int(period*k)+40 <= a.fine.n {
		if p, h := climb(x, n, period*k, a.weights(n)); h >= 0.8 {
			period = p / k
		}
	}
	hz := rate / period
	return hz, hz >= minHz && hz <= maxHz
}

// coarse returns the first key maximum of the NSDF of x within 0.8 of the
// highest. Peaks of a slowed signal fall between samples and look lower than
// they are, so 0.8 is the low end of what McLeod suggests; the full rate
// decides.
func (a *analyzer) coarse(x []float32) (float64, float64) {
	w := len(x)
	for i, v := range x {
		a.squares[i+1] = a.squares[i] + float64(v)*float64(v)
	}
	for tau := range a.nsdf {
		r := 0.0
		for j, v := range x[:w-tau] {
			r += float64(v) * float64(x[j+tau])
		}
		m := a.squares[w-tau] + a.squares[w] - a.squares[tau]
		a.nsdf[tau] = 0
		if m > 0 {
			a.nsdf[tau] = 2 * r / m
		}
	}
	n, keys, top := a.nsdf[:], 0, 0.0
	tau := 1
	for tau <= maxLag && n[tau] > 0 {
		tau++
	}
	for tau <= maxLag {
		for tau <= maxLag && n[tau] <= 0 {
			tau++
		}
		best := -1
		for ; tau <= maxLag && n[tau] > 0; tau++ {
			if best < 0 || n[tau] > n[best] {
				best = tau
			}
		}
		if tau > maxLag && (best < 0 || best >= maxLag) {
			break // still rising at the end
		}
		if best >= 2 {
			dx, h := parabola(n[best-1], n[best], n[best+1])
			a.keys[keys].lag, a.keys[keys].height = float64(best)+dx, h
			keys++
			top = max(top, h)
		}
	}
	for _, k := range a.keys[:keys] {
		if k.height >= 0.8*top {
			return k.lag, k.height
		}
	}
	return 0, 0
}

// weights returns a Hann window of n samples, made again only when n changes.
func (a *analyzer) weights(n int) []float64 {
	if len(a.hann) != n {
		a.hann = a.hann[:n]
		step := 2 * math.Pi / float64(n)
		c, s := math.Cos(step/2), math.Sin(step/2)
		dc, ds := math.Cos(step), math.Sin(step)
		for j := range a.hann {
			a.hann[j] = 0.5 - 0.5*c
			c, s = c*dc-s*ds, c*ds+s*dc
		}
	}
	return a.hann
}

// nsdf is the NSDF of the latest n samples of x and those tau before them,
// weighted by w if w is not nil. The sums are float64: near a long period
// neighboring lags differ by a few millionths.
func nsdf(x []float32, n, tau int, w []float64) float64 {
	end := len(x)
	p, q := x[end-n:], x[end-n-tau:end-tau]
	r, m := 0.0, 0.0
	if w == nil {
		for j, v := range p {
			a, b := float64(v), float64(q[j])
			r += a * b
			m += a*a + b*b
		}
	} else {
		for j, v := range p {
			a, b := float64(v), float64(q[j])
			r += w[j] * a * b
			m += w[j] * (a*a + b*b)
		}
	}
	if m <= 0 {
		return 0
	}
	return 2 * r / m
}

// climb walks from the lag nearest g to the nearest peak of the NSDF and
// returns its lag and height. It gives up beyond 6% of g, or it could walk
// down a valley to the peak at lag 0.
func climb(x []float32, n int, g float64, w []float64) (float64, float64) {
	c := max(3, int(math.Round(g)))
	start, limit := c, 2+int(0.06*g)
	if n+c+limit+2 > len(x) {
		return 0, 0
	}
	ym, y0, yp := nsdf(x, n, c-1, w), nsdf(x, n, c, w), nsdf(x, n, c+1, w)
	for {
		switch {
		case c-start > limit || start-c > limit:
			return 0, 0
		case yp > y0 && yp >= ym:
			c++
			ym, y0, yp = y0, yp, nsdf(x, n, c+1, w)
		case ym > y0:
			if c--; c < 3 {
				return 0, 0
			}
			yp, y0, ym = y0, ym, nsdf(x, n, c-1, w)
		default:
			dx, h := parabola(ym, y0, yp)
			return float64(c) + dx, h
		}
	}
}

func parabola(ym, y0, yp float64) (float64, float64) {
	d := ym - 2*y0 + yp
	if d >= 0 {
		return 0, y0
	}
	dx := 0.5 * (ym - yp) / d
	if math.Abs(dx) > 0.5 {
		return 0, y0
	}
	return dx, y0 - 0.25*(ym-yp)*dx
}

// track smooths what was heard for the display: a median of three takes
// single errors, a jump of more than 30 cents counts once it is heard twice,
// and the smoothing is quick after a jump and calm after a quarter second.
// needed is how many readings in a row must agree before c replaces the note
// shown. A string's overtones are where a reading most often goes wrong, so a
// jump to an octave or another overtone, up or down, must hold for 200 ms.
func (a *analyzer) needed(c float64) int {
	if !a.heard {
		return 2
	}
	d := math.Abs(c - a.smooth)
	for _, n := range [...]float64{2, 3, 4, 5, 6} {
		if math.Abs(d-1200*math.Log2(n)) <= 40 {
			return 19 // 200 ms of readings
		}
	}
	return 2
}

func (a *analyzer) track(hz float64, ok bool) {
	if !ok {
		if a.quiet += hop; a.quiet >= hold {
			a.heard, a.now = false, reading{note: -1}
		}
		return
	}
	a.quiet = 0
	c := 1200 * math.Log2(hz/440)
	const ms = 1000.0 * hop / rate
	if !a.heard || math.Abs(c-a.smooth) > 30 {
		// a new note shows once two readings in a row agree on it, so that
		// the bite of the pick shows nothing
		if a.pending > 0 && math.Abs(c-a.candidate) <= 30 {
			a.pending++
		} else {
			a.pending, a.candidate = 1, c
		}
		if a.pending >= a.needed(c) {
			a.heard, a.fresh, a.smooth, a.age, a.pending, a.medians = true, true, c, 0, 0, 0
		}
	} else {
		a.pending = 0
		// only readings of the note shown go into the median, so that a slip
		// to an overtone does not pull it
		a.median[a.medians%3] = c
		a.medians++
		m := c
		if a.medians >= 3 {
			x, y, z := a.median[0], a.median[1], a.median[2]
			m = max(min(x, y), min(max(x, y), z))
		}
		a.age += ms
		a.smooth += (1 - math.Exp(-ms/min(250, 30+0.5*a.age))) * (m - a.smooth)
	}
	a.show()
}

// show names the note. It changes only beyond 55 cents, so that a note
// halfway between two does not flicker.
func (a *analyzer) show() {
	if !a.heard {
		return
	}
	d := a.smooth - 1200*math.Log2(a.reference/440)
	n := a.now.note - 69
	if a.fresh || a.now.note < 0 || math.Abs(d-100*float64(n)) > 55 {
		n = int(math.Round(d / 100))
	}
	a.fresh = false
	a.now = reading{note: 69 + n, cents: d - 100*float64(n), frequency: 440 * math.Pow(2, a.smooth/1200)}
}
