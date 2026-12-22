package signal

import (
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// Convolver runs a sound through an impulse response of any length, such as of
// a cabinet or a hall, with no delay. The first taps are a plain filter; the
// rest goes through partitions which grow along the response (Gardner,
// "Efficient convolution without input-output delay", JAES 43(3), 1995), as
// overlap-save with the spectra of the past in a delay line. A partition of n
// frames starts 2n into the response or later, so it has the time of n frames
// for its work, which is spread evenly over them. What comes out does not
// depend on how many frames Process takes at a time.
type Convolver struct {
	response *Response // what is, or will be, played
	head     [2][]float32
	fade     int // frames into the change from head[0] to head[1]
	past     []float32
	at       int // in past
	fill     int // frames into a partition of the smallest size
	levels   []*level
	out      [smallest]float32
}

const (
	smallest = 64           // the frames of the smallest partitions
	headTaps = 2 * smallest // of the plain filter
	largest  = 16384
	change   = 512 // the frames that a fade to another response takes at least
)

// Plan is how responses are cut up.
type Plan struct {
	sizes []size
	least int // taps that the past is always kept for
}

// size is partitions of one length, the first of them twice that into the response.
type size struct{ length, parts int }

// Response is an impulse response made ready for any number of convolvers.
type Response struct {
	sizes  []size // with as many partitions as it needs of the past
	head   []float32
	levels [][]float32 // the spectra of its partitions, sixteen bins of each after another
}

// NewPlan finds the cheapest partitions for responses of up to room taps, and
// often of up to least. Going to a longer one than that, the sound from longer
// ago than was kept is missing.
func NewPlan(least, room int) Plan { return Plan{cut(room, smallest).sizes, least} }

// NewConvolver makes a convolver that plays a response.
func NewConvolver(response *Response) *Convolver {
	convolver := &Convolver{response: response, past: make([]float32, headTaps+1024), at: headTaps}
	convolver.head[0] = response.head
	for i, past := range response.Past(nil) {
		convolver.levels = append(convolver.levels, newLevel(response.sizes[i], past, response.levels[i]))
	}
	return convolver
}

// Past makes room for the spectra of the past that a response needs, where the
// one before it needs more or less.
func (r *Response) Past(before *Response) [][]float32 {
	all := make([][]float32, len(r.sizes))
	for i, size := range r.sizes {
		if before == nil || before.sizes[i] != size {
			all[i] = gentle.Make[float32](size.parts * 2 * size.length)
		}
	}
	return all
}

// needed is the partitions of the past for a response of some taps, in quarters
// of them all, so that a slightly longer one finds its room.
func (p Plan) needed(taps int) []size {
	all := slices.Clone(p.sizes)
	for i, size := range all {
		quarter := (size.parts + 3) / 4
		parts := (size.partsOf(max(taps, p.least)) + quarter - 1) / quarter * quarter
		all[i].parts = min(max(parts, 1), size.parts)
	}
	return all
}

// partsOf is how many of the partitions a response of some taps fills.
func (s size) partsOf(taps int) int { return min(max(taps-s.length-1, 0)/s.length, s.parts) }

// Size returns the bytes of a response of some taps, those that each convolver
// of it has for itself, and how many of both it goes through in frames.
func (p Plan) Size(taps, frames int) (response, own, streamed int) {
	for i, size := range p.needed(taps) {
		parts := p.sizes[i].partsOf(taps)
		response += parts * 8 * size.length
		own += (size.parts + 8) * 8 * size.length
		// the products, two transforms whose passes read and write, and what is
		// around them
		around := (4*passes(2*size.length) + 4) * 8 * size.length
		streamed += (2*parts*8*size.length + around) * min(frames, size.length) / size.length
	}
	return response, own, streamed
}

type division struct {
	sizes []size
	cost  int
}

// cut finds the cheapest partitions for a response, from those of some frames
// on.
func cut(taps, frames int) (best division) {
	if taps <= 2*frames {
		return best
	}
	cost := func(parts int) int { return 6*(2*passes(2*frames)+3) + parts }
	parts := (taps - frames - 1) / frames
	best = division{[]size{{frames, parts}}, cost(parts)}
	for next := 2 * frames; next <= largest && 2*next < taps; next *= 2 {
		rest := cut(taps, next)
		parts := 2*next/frames - 2
		if c := cost(parts) + rest.cost; c < best.cost {
			best = division{append([]size{{frames, parts}}, rest.sizes...), c}
		}
	}
	return best
}

// Prepare makes a response ready. It may take a while, outside of the audio
// loop.
func (p Plan) Prepare(impulse []float32) *Response {
	ready := &Response{sizes: p.needed(len(impulse)), head: make([]float32, headTaps)}
	copy(ready.head, impulse)
	for _, size := range p.sizes {
		double := 2 * size.length
		rest := impulse[min(len(impulse), double):]
		parts := size.partsOf(len(impulse))
		spectra := gentle.Make[float32](parts * double)
		transform, frame, spectrum := NewTransform(double), make([]float32, double), make([]float32, double)
		for p := range parts {
			clear(frame)
			for i, v := range rest[p*size.length : min(len(rest), (p+1)*size.length)] {
				frame[i] = v / float32(double) // the inverse transform makes it that many times as loud
			}
			transform.Forward(spectrum, frame)
			for bin := 0; bin < double; bin += 32 {
				copy(spectra[bin*parts+p*32:], spectrum[bin:bin+32])
			}
			if (p+1)*double%(16<<10) == 0 {
				gentle.Rest()
			}
		}
		ready.levels = append(ready.levels, spectra)
	}
	return ready
}

// Use goes over to another response of the same plan, with the Past that it
// needs after the last one, while the sound rings on: each partition fades to
// the new one as its turn comes.
func (c *Convolver) Use(response *Response, past [][]float32) {
	c.response = response
	for i, room := range past {
		if room != nil {
			c.levels[i].wanted = room
		}
	}
}

// Process convolves samples in place.
func (c *Convolver) Process(samples []float32) {
	for len(samples) > 0 {
		count := min(len(samples), smallest-c.fill)
		chunk := samples[:count]
		samples = samples[count:]
		if c.at+count > len(c.past) {
			copy(c.past, c.past[c.at-headTaps:c.at])
			c.at = headTaps
		}
		copy(c.past[c.at:], chunk)
		for _, level := range c.levels {
			level.write(chunk)
		}
		out := c.out[:count]
		clear(out)
		convolve(&out[0], &c.past[c.at], &c.head[0][0], count, headTaps)
		if c.head[1] == nil && &c.head[0][0] != &c.response.head[0] {
			c.head[1], c.fade = c.response.head, 0
		}
		if c.head[1] != nil {
			var to [smallest]float32
			convolve(&to[0], &c.past[c.at], &c.head[1][0], count, headTaps)
			for i, v := range out {
				c.fade = min(c.fade+1, change)
				out[i] = v + (to[i]-v)*float32(c.fade)/change
			}
			if c.fade == change {
				c.head[0], c.head[1] = c.head[1], nil
			}
		}
		c.at += count
		for i, level := range c.levels {
			level.play(out)
			if level.fill == level.length {
				level.next(c.response.levels[i])
			}
		}
		copy(chunk, out)
		c.fill = (c.fill + count) % smallest
	}
}

// level is the partitions of one size.
type level struct {
	size
	transform *Transform
	past      []float32    // the spectra of the last parts blocks, kept as those of a Response
	at        int          // the newest of them
	wanted    []float32    // the room to keep them in from when it can be
	before    []float32    // the room they were in, while they move from it
	start     int          // the newest in there
	frames    [3][]float32 // the block before and the one coming in; the next one; the one in work
	now       int          // which of frames comes in
	fill      int          // frames of it
	spectrum  []float32
	from, to  []float32    // the response in work, and the one it fades to or nil
	making    [2][]float32 // what comes of each, for the block after this
	playing   [2][]float32 // what comes out now
	fades     [2]int       // how many blocks of a fade making and playing are, or 0
	step      int          // of the work
	unit      int          // of the step
	done      int          // what the work has cost
	total     int
}

func newLevel(size size, past, spectra []float32) *level {
	double := 2 * size.length
	level := &level{size: size, transform: NewTransform(double), past: past, wanted: past, spectrum: make([]float32, double), from: spectra}
	for i := range level.frames {
		level.frames[i] = make([]float32, double)
	}
	for i := range level.making {
		level.making[i], level.playing[i] = make([]float32, size.length), make([]float32, size.length)
	}
	return level
}

func (l *level) write(samples []float32) {
	copy(l.frames[l.now][l.length+l.fill:], samples)
	copy(l.frames[(l.now+1)%3][l.fill:], samples)
}

// play adds what comes out to the output, and does as much of the work as the frames
// give time for.
func (l *level) play(output []float32) {
	now, next := l.playing[0][l.fill:], l.playing[1][l.fill:]
	if l.fades[1] > 0 {
		at, scale := (l.fades[1]-1)*l.length+l.fill, 1/float32(max(l.length, change))
		for i := range output {
			output[i] += now[i] + (next[i]-now[i])*float32(at+i)*scale
		}
	} else {
		accumulate(&output[0], &now[0], len(output))
	}
	l.fill += len(output)
	l.work(l.total * l.fill / l.length)
}

// next starts on the block that has come in, towards a response.
func (l *level) next(spectra []float32) {
	l.making, l.playing = l.playing, l.making
	l.fades[1] = l.fades[0]
	if l.fades[0]*l.length >= change {
		l.from, l.fades[0] = l.to, 0
	}
	if l.fades[0] > 0 {
		l.fades[0]++
	} else if len(spectra) != len(l.from) || len(spectra) > 0 && &spectra[0] != &l.from[0] {
		l.to, l.fades[0] = spectra, 1
	}
	l.now, l.fill = (l.now+1)%3, 0
	l.at = (l.at + l.parts - 1) % l.parts
	l.before = nil
	// less room has to wait until nothing longer plays
	if more := len(l.wanted) - len(l.past); more > 0 || more < 0 && l.fades[0] == 0 {
		l.before, l.start = l.past, l.at
		l.past, l.at, l.parts = l.wanted, 0, len(l.wanted)/(2*l.length)
	}
	l.step, l.unit, l.done, l.total = 0, 0, 0, 0
	for i := range l.steps() {
		l.total += l.cost(i) * l.transform.units
	}
}

// The work is the transform of the block, its passes and its last part, and then,
// for each response, the sum of the products, the inverse transform and the copy of
// what it makes.
func (l *level) steps() int {
	each := l.transform.passes() + 3
	if l.fades[0] > 0 {
		return l.transform.passes() + 1 + 2*each
	}
	return l.transform.passes() + 1 + each
}

// kind tells which response a step is for and its place among the steps of it.
func (l *level) kind(step int) (side, index int, spectra []float32) {
	step -= l.transform.passes() + 1
	each := l.transform.passes() + 3
	if step < each {
		return 0, step, l.from
	}
	return 1, step - each, l.to
}

// cost is roughly what a unit of a step takes: the product with a partition
// is 1.
func (l *level) cost(step int) int {
	passes := l.transform.passes()
	if step < passes {
		return 3
	}
	if step == passes {
		return 6 + len(l.before)/(4*l.length)
	}
	_, index, spectra := l.kind(step)
	switch {
	case index == 0:
		return 1 + len(spectra)/(2*l.length)
	case len(spectra) == 0:
		return 0
	case index == 1:
		return 4
	case index == passes+2:
		return 1
	}
	return 3
}

func (l *level) work(target int) {
	units := l.transform.units
	for l.done < target {
		cost := l.cost(l.step)
		count := min(((target-l.done)/max(cost, 1)+8)&^7, units-l.unit)
		if cost > 0 {
			l.run(l.unit, l.unit+count)
		} else {
			count = units
		}
		l.done += count * cost
		if l.unit += count; l.unit == units {
			l.step++
			l.unit = 0
		}
	}
}

// run does units from to to of a step.
func (l *level) run(from, to int) {
	transform, passes := l.transform, l.transform.passes()
	block := l.frames[(l.now+2)%3]
	switch {
	case l.step < passes:
		transform.pass(l.step, block, from, to)
		return
	case l.step == passes:
		transform.part(l.spectrum, from, to)
		for bin := from * 8; bin < to*8; bin += 32 {
			if l.before != nil {
				l.move(bin)
			}
			copy(l.past[bin*l.parts+l.at*32:], l.spectrum[bin:bin+32])
		}
		return
	}
	side, index, spectra := l.kind(l.step)
	switch parts := len(spectra) / (2 * l.length); {
	case parts == 0:
		clear(l.making[side][from*4 : to*4])
	case index == 0:
		at := from * 8
		multiply(&l.spectrum[at], &l.past[at*l.parts], &spectra[at*parts], (to-from)/4, l.parts, l.at, parts)
		if from == 0 {
			// bin 0 holds two real bins, which multiply takes for a complex one
			var low, top float32
			for p := range parts {
				samples := l.past[(l.at+p)%l.parts*32:]
				low += samples[0] * spectra[p*32]
				top += samples[4] * spectra[p*32+4]
			}
			l.spectrum[0], l.spectrum[4] = low, top
		}
	case index == 1:
		transform.join(l.spectrum, from, to)
	case index < passes+2:
		transform.pass(index-2, transform.work[0], from, to)
	default:
		// the first half is of the block before
		if from = max(from, transform.units/2); from < to {
			swap(&l.making[side][8*from-l.length], &transform.result()[8*from], to-from)
		}
	}
}

// move copies sixteen bins of the past from the room before, but for the newest,
// which is still to come. In more room the oldest come in quieter, or what a late
// tap makes of them would start with a click.
func (l *level) move(bin int) {
	parts := len(l.before) / (2 * l.length)
	quieter := min(16, parts)
	if l.parts <= parts {
		quieter = 0
	}
	for i := 1; i < min(parts, l.parts); i++ {
		to := l.past[bin*l.parts+i*32:][:32]
		copy(to, l.before[bin*parts+(l.start+i)%parts*32:])
		if left := parts - i; left < quieter {
			for bin := range to {
				to[bin] *= float32(left) / float32(quieter)
			}
		}
	}
}

// These are in convolver_arm64.s.

// multiply puts the products of so many parts, spectra of the input and of the
// response, added up, in sum, for blocks of sixteen bins. The input is a ring of
// room spectra which starts at at.
//
//go:noescape
func multiply(sum, input, response *float32, blocks, room, at, parts int)

// convolve adds the input through a filter to the output:
// output[t] += response[k]·input[t-k].
//
//go:noescape
func convolve(output, input, response *float32, count, taps int)

// accumulate adds so many frames of the input to the output.
//
//go:noescape
func accumulate(output, input *float32, count int)

// dot returns the sum of the products of so many frames, a multiple of 4.
//
//go:noescape
func dot(input, response *float32, count int) float32
