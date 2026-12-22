package tuner

import "math"

// The pitch is found in three steps, after McLeod and Wyvill, "A Smarter Way
// to Find Pitch" (2005): a coarse period from the normalized square
// difference function, here the similarity, of the input slowed to 6 or 3 kHz, the octave
// from candidate periods compared at the full rate, then the period itself
// from a Hann-weighted one at the full rate.
const (
	rate         = 48000
	hop          = 512 // samples between analyses
	fineSize     = 8192
	window       = 256 // of the coarse one, at 6 or 3 kHz
	maxLag       = 128
	minFrequency = 25
	maxFrequency = 1500
	span         = 960  // 20 ms, the shortest sum at the full rate
	clean        = 8192 // samples that must pass after a broken one
	hold         = rate // how long the last note stays after the sound stops
)

type ring struct {
	buffer []float32 // written twice, so that the latest samples are one slice
	pushed int
}

func newRing(size int) ring { return ring{buffer: make([]float32, 2*size)} }

func (r *ring) push(value float32) {
	s := len(r.buffer) / 2
	i := r.pushed % s
	r.buffer[i], r.buffer[i+s] = value, value
	r.pushed++
}

// last returns the latest samples, oldest first.
func (r *ring) last(count int) []float32 {
	s := len(r.buffer) / 2
	e := (r.pushed-1)%s + s + 1
	return r.buffer[e-count : e]
}

type reading struct {
	note             int // as in MIDI, -1 while nothing is heard
	cents, frequency float64
}

type analyzer struct {
	reference          float64
	offsetX, offsetY   float64
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
	fine, six, three   ring
	sixTaps            [127]float32
	threeTaps          [31]float32
	samples            int
	broken             int
	open               bool
	similarity         [maxLag + 2]float64
	squares            [window + 1]float64
	keys               [maxLag]struct{ lag, height float64 }
	window             []float64

	heard, fresh bool
	smooth, age  float64 // cents from 440 Hz; milliseconds on the note
	candidate    float64 // cents of a new note heard once, or NaN
	median       [3]float64
	medians      int
	quiet        int
	now          reading
}

func newAnalyzer(reference float64) *analyzer {
	analyzer := &analyzer{
		reference: reference,
		fine:      newRing(fineSize),
		six:       newRing(1024),
		three:     newRing(1024),
		window:    make([]float64, 0, fineSize),
		now:       reading{note: -1},
		candidate: math.NaN(),
	}
	// A Butterworth low-pass at 5 kHz takes most of the hiss and keeps the
	// third harmonic of the highest note.
	w := 2 * math.Pi * 5000 / rate
	alpha, c := math.Sin(w)/math.Sqrt2, math.Cos(w)
	a0 := 1 + alpha
	analyzer.b0, analyzer.b1, analyzer.b2 = (1-c)/2/a0, (1-c)/a0, (1-c)/2/a0
	analyzer.a1, analyzer.a2 = -2*c/a0, (1-alpha)/a0
	lowPass(analyzer.sixTaps[:], 2200.0/rate)
	lowPass(analyzer.threeTaps[:], 1100.0/6000)
	return analyzer
}

// lowPass fills taps with a Blackman-windowed sinc that cuts at cutoff, in
// cycles per sample.
func lowPass(taps []float32, cutoff float64) {
	order := float64(len(taps) - 1)
	response := make([]float64, len(taps))
	sum := 0.0
	for i := range response {
		n := float64(i) - order/2
		response[i] = 2 * cutoff
		if n != 0 {
			response[i] = math.Sin(2*math.Pi*cutoff*n) / (math.Pi * n)
		}
		response[i] *= 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/order) + 0.08*math.Cos(4*math.Pi*float64(i)/order)
		sum += response[i]
	}
	for i := range response {
		taps[i] = float32(response[i] / sum)
	}
}

func dot(taps, samples []float32) float32 {
	var s float32
	for i, t := range taps {
		s += t * samples[i]
	}
	return s
}

// step takes one sample and reports whether a.now is new.
func (a *analyzer) step(sample float32) bool {
	input := float64(sample)
	if math.IsNaN(input) || math.IsInf(input, 0) {
		input, a.broken = 0, clean
	}
	a.broken = max(0, a.broken-1)
	above := input - a.offsetX + 0.9996*a.offsetY // takes out what is below 3 Hz
	a.offsetX, a.offsetY = input, above
	output := a.b0*above + a.b1*a.x1 + a.b2*a.x2 - a.a1*a.y1 - a.a2*a.y2
	a.x2, a.x1, a.y2, a.y1 = a.x1, above, a.y1, output
	a.fine.push(float32(output))
	if a.fine.pushed%8 == 0 {
		a.six.push(dot(a.sixTaps[:], a.fine.last(len(a.sixTaps))))
		if a.six.pushed%2 == 0 {
			a.three.push(dot(a.threeTaps[:], a.six.last(len(a.threeTaps))))
		}
	}
	a.samples++
	if a.samples%hop != 0 || a.six.pushed < window {
		return false
	}
	frequency, ok := 0.0, a.broken == 0 && a.gate()
	if ok {
		frequency, ok = a.estimate()
	}
	a.track(frequency, ok)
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
		if a.three.pushed < window {
			return 0, false
		}
		lag, height = a.coarse(a.three.last(window))
		lag *= 2
	}
	if lag == 0 || height < 0.8 {
		return 0, false
	}
	samples := a.fine.last(fineSize)
	var periods, heights [4]float64
	top := 0.0
	for i, ratio := range [4]float64{1.0 / 3, 0.5, 1, 2} {
		guess := lag * 8 * ratio
		if rate/guess > maxFrequency*1.06 || rate/guess < minFrequency/1.06 {
			continue
		}
		// Every candidate must be checked before anything is shown: a low
		// note with a strong second harmonic would show an octave too high.
		count := max(int(guess), span)
		if count+int(guess)+40 > a.fine.pushed {
			return 0, false
		}
		periods[i], heights[i] = climb(samples, count, guess, nil)
		top = max(top, heights[i])
	}
	period := 0.0
	for i, height := range heights {
		if height >= 0.9*top && height > 0 {
			if height >= 0.8 {
				period = periods[i]
			}
			break
		}
	}
	if period == 0 {
		return 0, false
	}
	// A short period is measured over several, at least 20 ms, and over two
	// periods of a Hann window, which keeps a decaying note from pulling it.
	periodCount := max(1, math.Round(span/period))
	n := max(int(2*period), span)
	if n+int(period*periodCount)+40 <= a.fine.pushed {
		if p, h := climb(samples, n, period*periodCount, a.weights(n)); h >= 0.8 {
			period = p / periodCount
		}
	}
	frequency := rate / period
	return frequency, frequency >= minFrequency && frequency <= maxFrequency
}

// coarse returns the first key maximum of the similarity within 0.8 of the
// highest. Peaks of a slowed signal fall between samples and look lower than
// they are, so 0.8 is the low end of what McLeod suggests; the full rate
// decides.
func (a *analyzer) coarse(samples []float32) (float64, float64) {
	width := len(samples)
	for i, v := range samples {
		a.squares[i+1] = a.squares[i] + float64(v)*float64(v)
	}
	for lag := range a.similarity {
		correlation := 0.0
		for j, v := range samples[:width-lag] {
			correlation += float64(v) * float64(samples[j+lag])
		}
		power := a.squares[width-lag] + a.squares[width] - a.squares[lag]
		a.similarity[lag] = 0
		if power > 0 {
			a.similarity[lag] = 2 * correlation / power
		}
	}
	similar, keys, top := a.similarity[:], 0, 0.0
	lag := 1
	for lag <= maxLag && similar[lag] > 0 {
		lag++
	}
	for lag <= maxLag {
		for lag <= maxLag && similar[lag] <= 0 {
			lag++
		}
		best := -1
		for ; lag <= maxLag && similar[lag] > 0; lag++ {
			if best < 0 || similar[lag] > similar[best] {
				best = lag
			}
		}
		if lag > maxLag && (best < 0 || best >= maxLag) {
			break // still rising at the end
		}
		if best >= 2 {
			shift, height := parabola(similar[best-1], similar[best], similar[best+1])
			a.keys[keys].lag, a.keys[keys].height = float64(best)+shift, height
			keys++
			top = max(top, height)
		}
	}
	for _, peak := range a.keys[:keys] {
		if peak.height >= 0.8*top {
			return peak.lag, peak.height
		}
	}
	return 0, 0
}

// weights returns a Hann window of count samples, made again only when that changes.
func (a *analyzer) weights(count int) []float64 {
	if len(a.window) != count {
		a.window = a.window[:count]
		step := 2 * math.Pi / float64(count)
		cosine, sine := math.Cos(step/2), math.Sin(step/2)
		cosineStep, sineStep := math.Cos(step), math.Sin(step)
		for j := range a.window {
			a.window[j] = 0.5 - 0.5*cosine
			cosine, sine = cosine*cosineStep-sine*sineStep, cosine*sineStep+sine*cosineStep
		}
	}
	return a.window
}

// similarity is that of the latest count samples and those lag before them,
// weighted unless weights is nil. The sums are float64: near a long period
// neighboring lags differ by a few millionths.
func similarity(samples []float32, count, lag int, weights []float64) float64 {
	end := len(samples)
	latest, before := samples[end-count:], samples[end-count-lag:end-lag]
	correlation, power := 0.0, 0.0
	if weights == nil {
		for j, v := range latest {
			a, b := float64(v), float64(before[j])
			correlation += a * b
			power += a*a + b*b
		}
	} else {
		for j, v := range latest {
			a, b := float64(v), float64(before[j])
			correlation += weights[j] * a * b
			power += weights[j] * (a*a + b*b)
		}
	}
	if power <= 0 {
		return 0
	}
	return 2 * correlation / power
}

// climb walks from the lag nearest guess to the nearest peak of the similarity and
// returns its lag and height. It gives up beyond 6% of guess, or it could walk
// down a valley to the peak at lag 0.
func climb(samples []float32, count int, guess float64, weights []float64) (float64, float64) {
	center := max(3, int(math.Round(guess)))
	start, limit := center, 2+int(0.06*guess)
	if count+center+limit+2 > len(samples) {
		return 0, 0
	}
	left, middle, right := similarity(samples, count, center-1, weights), similarity(samples, count, center, weights), similarity(samples, count, center+1, weights)
	for {
		switch {
		case center-start > limit || start-center > limit:
			return 0, 0
		case right > middle && right >= left:
			center++
			left, middle, right = middle, right, similarity(samples, count, center+1, weights)
		case left > middle:
			if center--; center < 3 {
				return 0, 0
			}
			right, middle, left = middle, left, similarity(samples, count, center-1, weights)
		default:
			shift, height := parabola(left, middle, right)
			return float64(center) + shift, height
		}
	}
}

func parabola(left, middle, right float64) (float64, float64) {
	curvature := left - 2*middle + right
	if curvature >= 0 {
		return 0, middle
	}
	shift := 0.5 * (left - right) / curvature
	if math.Abs(shift) > 0.5 {
		return 0, middle
	}
	return shift, middle - 0.25*(left-right)*shift
}

// track smooths what was heard for the display: a median of three takes
// single errors, a jump of more than 30 cents counts once it is heard twice,
// and the smoothing is quick after a jump and calm after a quarter second.
func (a *analyzer) track(frequency float64, ok bool) {
	if !ok {
		if a.quiet += hop; a.quiet >= hold {
			a.heard, a.now = false, reading{note: -1}
		}
		return
	}
	a.quiet = 0
	pitch := 1200 * math.Log2(frequency/440)
	const elapsed = 1000.0 * hop / rate
	// A reading within 30 cents of the pitch shown follows it, through a
	// median of three that drops a stray one and a smoothing that grows
	// slower as the note settles. Any other reading is a new note, shown once
	// the next reading agrees with it, so that the pick's attack shows nothing.
	if a.heard && math.Abs(pitch-a.smooth) <= 30 {
		a.candidate = math.NaN()
		a.median[a.medians%3] = pitch
		a.medians++
		middle := pitch
		if a.medians >= 3 {
			x, y, z := a.median[0], a.median[1], a.median[2]
			middle = max(min(x, y), min(max(x, y), z))
		}
		a.age += elapsed
		a.smooth += (1 - math.Exp(-elapsed/min(250, 30+0.5*a.age))) * (middle - a.smooth)
	} else if math.Abs(pitch-a.candidate) <= 30 {
		a.heard, a.fresh, a.smooth, a.age, a.medians = true, true, pitch, 0, 0
		a.candidate = math.NaN()
	} else {
		a.candidate = pitch
	}
	a.show()
}

// show names the note. It changes only beyond 55 cents, so that a note
// halfway between two does not flicker.
func (a *analyzer) show() {
	if !a.heard {
		return
	}
	distance := a.smooth - 1200*math.Log2(a.reference/440)
	semitones := a.now.note - 69
	if a.fresh || a.now.note < 0 || math.Abs(distance-100*float64(semitones)) > 55 {
		semitones = int(math.Round(distance / 100))
	}
	a.fresh = false
	a.now = reading{note: 69 + semitones, cents: distance - 100*float64(semitones), frequency: 440 * math.Pow(2, a.smooth/1200)}
}
