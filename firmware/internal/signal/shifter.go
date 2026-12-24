package signal

import "math"

// Splice is the law by which a Shifter goes on when its reader runs out of sound,
// all in frames.
//
// Without Jumps the reader goes to where the sound is most like what it plays,
// between Least and Most away, and both are as loud together as each: the search is
// that of WSOLA, W. Verhelst, "Overlap-add methods for time-scaling of speech" (2000).
// With Jumps it goes by these in a row, whatever it finds there, straight from one to
// the other, as the first machines did.
type Splice struct {
	Near, Far   float32 // how long ago it reads; at the end of a fade no less than Near
	Least, Most float32
	Jumps       []float32
	Fade        float32 // of the output; a fast reader without Jumps has less time
	Steps       float32 // of the fade, if it is a staircase
	Fresh       bool    // it goes to the newest sound at a pick, so that the attack comes at once
	Chords      bool    // the partials take over where it would have to jump within a chord
}

// Shifter plays a sound at another pitch.
type Shifter struct {
	Splice // may change, but for longer Far and for Chords
	picks
	low    [2]StateVariable // takes away what would end up past half the rate
	tuned  float32
	frames []float32 // twice, so that any stretch is in one piece
	small  []float32 // every eighth
	at     int
	sum    float32

	head, old  float32 // how long ago it reads, and would have without the jump
	part, step float32 // of the fade from old to head, while step is not 0
	alike      float32 // how alike the two sound
	reach      float32 // how far a slow reader falls behind before it jumps
	jumped     int     // of the Jumps in a row
	heard      int     // of the picks
	spent      bool    // it would have to jump to where the sound is not alike

	partials         *Partials
	shifted          *Shifted
	gathered, voiced [Stretch]float32
	count            int     // of those gathered
	share, turn      float32 // of the partials in what is heard, and its step
}

const (
	shifterEvery    = 8 // frames to one of the copy on which a search begins
	shifterCompared = Rate * 15 / 1000
	shifterNearest  = 3   // frames ago that a reader may read
	shifterSame     = .99 // how alike two places have to be for a jump that nobody hears
	shifterKnown    = Rate * 120 / 1000
	shifterOnset    = Rate / 400
)

// NewShifter makes a shifter for a law.
func NewShifter(splice Splice) *Shifter {
	size := 4096
	for float32(size) < splice.Far+splice.Most+2048 {
		size *= 2
	}
	shifter := &Shifter{Splice: splice, frames: make([]float32, 2*size), small: make([]float32, 2*size/shifterEvery), head: splice.Near, reach: Rate / 250}
	if splice.Chords {
		shifter.partials = NewPartials()
		shifter.shifted = NewShifted(shifter.partials)
	}
	return shifter
}

// Process plays in at a ratio of its pitch for each frame. Below 0 it plays backwards.
func (s *Shifter) Process(out, in, ratio []float32) {
	for i, sample := range in {
		ratio := ratio[i]
		if s.at%16 == 0 && s.tuned != ratio {
			s.tuned = ratio
			frequency := 21000 / max(ratio, -ratio, 1)
			s.low[0].Tune(frequency, 0.541)
			s.low[1].Tune(frequency, 1.307)
		}
		if !(sample*sample < 1e6) { // a fault, also not a number
			sample = 0
		}
		s.write(sample)
		if s.partials == nil {
			out[i] = s.read(ratio)
		} else {
			out[i] = s.voice(ratio)
		}
	}
}

func (s *Shifter) write(sample float32) {
	s.next(sample)
	sample, _, _ = s.low[0].Process(sample)
	sample, _, _ = s.low[1].Process(sample)
	size := len(s.frames) / 2
	s.at = (s.at + 1) % size
	s.frames[s.at], s.frames[s.at+size] = sample, sample
	s.sum += sample
	if s.at%shifterEvery == shifterEvery-1 {
		i := s.at / shifterEvery
		s.small[i], s.small[i+size/shifterEvery] = s.sum, s.sum
		s.sum = 0
	}
	if s.partials == nil {
		return
	}
	s.gathered[s.count] = sample
	if s.count = (s.count + 1) % Stretch; s.count == 0 {
		s.partials.Listen(&s.gathered)
	}
}

// from returns the sound from frames ago, by a cubic Hermite curve.
func (s *Shifter) from(frames float32) float32 {
	n := int(frames)
	part := frames - float32(n)
	i := s.at + len(s.frames)/2 - n - 2
	around := s.frames[i : i+4 : i+4]
	y0, y1, y2, y3 := around[3], around[2], around[1], around[0]
	c1 := 0.5 * (y2 - y0)
	c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
	c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
	return ((c3*part+c2)*part+c1)*part + y1
}

// read moves the reader on by a frame.
func (s *Shifter) read(ratio float32) float32 {
	drift := 1 - ratio
	s.head += drift
	// a long fade is broken off for a pick, a short one is not: that sounds worse than to be late
	if s.Fresh && s.heard != s.onsets && (s.step == 0 || 1-s.part > Rate/80*s.step) {
		s.heard, s.spent = s.onsets, false
		s.refresh(drift)
	}
	if s.step == 0 {
		switch {
		case s.spent: // it runs on for as long as it is still heard
		case len(s.Jumps) > 0:
			if s.jumped > 0 || drift < 0 && s.head <= s.Near-drift*s.Fade || drift > 0 && s.head >= s.Far {
				s.jump(s.head+s.Jumps[s.jumped], 0, s.Fade)
				s.jumped = (s.jumped + 1) % len(s.Jumps)
			}
		case drift < 0:
			s.up(drift)
		case s.head > s.Near+s.reach:
			s.down(drift)
		}
	}
	last := float32(len(s.frames)/2 - 8)
	s.head = min(max(s.head, 1), last)
	output := s.from(s.head)
	if s.step == 0 {
		return output
	}
	s.old = min(max(s.old+drift, 1), last)
	g := s.part
	if len(s.Jumps) == 0 {
		g *= g * (3 - 2*g)
	}
	if s.Steps > 0 {
		g = float32(int(g*s.Steps)) / s.Steps
	}
	output = g*output + (1-g)*s.from(s.old)
	if len(s.Jumps) == 0 {
		output /= float32(math.Sqrt(float64(1 - 2*g*(1-g)*(1-s.alike))))
	}
	if s.part += s.step; s.part >= 1 {
		s.step = 0
	}
	return output
}

func (s *Shifter) jump(to, alike, frames float32) {
	s.old, s.head, s.alike, s.part, s.step = s.head, to, alike, 0, 1/frames
}

// runway is how long ago a fast reader has to begin a fade.
func (s *Shifter) runway(drift float32) (least, fade float32) {
	if fade = s.Fade; len(s.Jumps) == 0 {
		fade = min(fade, 0.64*fade/-drift)
	}
	return s.Near - drift*fade, fade
}

// refresh goes to a string just picked.
func (s *Shifter) refresh(drift float32) {
	to := s.Near + Rate*7/10000
	if drift < 0 {
		least, _ := s.runway(drift)
		to = least + Rate/250
	}
	s.reach, s.jumped = Rate/250, 0
	if s.step != 0 && s.part < 0.5 {
		s.head = s.old
	}
	if s.head > to+Rate/1000 {
		s.jump(to, 0, shifterOnset)
	}
}

func (s *Shifter) up(drift float32) {
	least, fade := s.runway(drift)
	settled := s.settled()
	if settled {
		least -= Stretch * drift
	}
	if s.head >= least {
		return
	}
	short := int(max(least, s.Least))
	most := int(s.Most)
	if s.Fresh { // not back past a pick, which would sound twice
		most = min(max(s.since-short, short), most)
	}
	back, alike := s.search(int(s.head), int(s.head), short, most)
	if s.spent = settled && alike < shifterSame; !s.spent {
		s.jump(s.head+back, alike, fade)
	}
}

func (s *Shifter) down(drift float32) {
	// it falls further behind during the fade, which the jump must make up for
	fade := min(s.Fade, s.Fade/drift)
	short := max(s.Least, 1.5*drift*fade, s.head-s.Most)
	if s.head < s.Near+short+2*shifterEvery {
		return
	}
	back, alike := s.search(int(s.head), 0, int(s.Near-s.head), -int(short))
	if s.reach < s.Far-s.Near && (alike < shifterSame || back < s.Near+shifterEvery-s.head) {
		s.reach = max(s.reach+Rate/200, s.head-s.Near) // a longer jump may fit better
		return
	}
	s.reach = min(max(-back+2*shifterEvery, Rate/250), s.Far-s.Near)
	if s.spent = s.settled() && alike < shifterSame; !s.spent {
		s.jump(s.head+back, alike, fade)
	}
}

// search finds the jump, from least to most frames back, after which the sound
// is most like that of at frames ago and up to ahead later.
func (s *Shifter) search(at, ahead, least, most int) (back, alike float32) {
	size := len(s.frames) / 2
	end := max(at-min(ahead, shifterCompared), 0)
	var room [512]float32
	index := (s.at+1-end)/shifterEvery + size/shifterEvery
	all := room[:min(most/shifterEvery-least/shifterEvery+1, len(room))]
	likeness(all, s.small, index, least/shifterEvery, shifterCompared/shifterEvery, 2)
	best := (least/shifterEvery + highest(all)) * shifterEvery
	// then between frames around it
	from := min(max(best-shifterEvery, least), most-2*shifterEvery)
	around := room[:2*shifterEvery+1]
	likeness(around, s.frames, s.at+size+1-end, from, shifterCompared, 4)
	place := highest(around)
	back = float32(from + place)
	if place > 0 && place < 2*shifterEvery {
		before, top, after := around[place-1], around[place], around[place+1]
		back += 0.5 * (after - before) / (2*top - before - after + 1e-9)
	}
	return back, max(around[place], 0)
}

// likeness puts in out the correlation, from -1 to 1, of a span of a sound up to its
// end with what lies least earlier, then one more earlier, and so on. It takes every
// step-th frame of the span.
func likeness(out, sound []float32, end, least, span, step int) {
	var few [shifterCompared / 4]float32
	parts, size := few[:span/step], float32(0)
	for i := range parts {
		parts[i] = sound[end-span+i*step]
		size += parts[i] * parts[i]
	}
	for start := end - span - least - Lags + 1; len(out) > 0; start -= Lags {
		var products, squares [Lags]float32
		Correlate(&products, &squares, parts, sound[start:], step)
		count := min(len(out), Lags)
		for i := range count {
			out[i] = products[Lags-1-i] / (float32(math.Sqrt(float64(size*squares[Lags-1-i]))) + 1e-9)
		}
		out = out[count:]
	}
}

func highest(samples []float32) (at int) {
	for i, v := range samples {
		if v > samples[at] {
			at = i
		}
	}
	return at
}

// settled tells when the partials of what is heard are known.
func (s *Shifter) settled() bool {
	return s.partials != nil && s.since > shifterKnown && s.whole > 1e-9 && !s.fell()
}

// voice plays by the reader at first, which has the attack at once, and as soon as
// that would have to jump within a chord, by the partials, which take over at the
// same phase and stay until the next pick.
func (s *Shifter) voice(ratio float32) float32 {
	if s.share > 0 && s.turn >= 0 && (s.heard != s.onsets || s.fell()) {
		if s.share == 1 {
			s.head, s.step, s.heard = float32(len(s.frames)/2), 0, s.onsets
			s.refresh(1 - ratio)
			s.step = 0
		}
		s.spent = false
		s.turn = -1.0 / shifterOnset
	}
	// half a stretch after the partials were heard, which shares the work out
	place := (s.count + Stretch/2) % Stretch
	if place == 0 {
		if s.spent && s.share == 0 && s.turn == 0 {
			fade := s.Fade
			if ratio > 1 {
				fade = min(fade, max((s.head-shifterNearest)/(ratio-1), shifterOnset))
			}
			s.shifted.Align(s.partials, s.head-Stretch/2, ratio)
			s.turn = 1 / fade
		}
		if s.turn > 0 || s.share > 0 {
			s.shifted.Play(&s.voiced, s.partials, ratio)
		}
	}
	if s.turn == 0 && s.share == 1 {
		return s.voiced[place]
	}
	output := s.read(ratio)
	if s.turn == 0 {
		return output
	}
	s.share = min(max(s.share+s.turn, 0), 1)
	g := s.share * s.share * (3 - 2*s.share)
	output = g*s.voiced[place] + (1-g)*output
	if s.turn < 0 {
		output /= float32(math.Sqrt(float64(1 - 2*g*(1-g))))
	}
	if s.share == 0 || s.share == 1 {
		s.turn = 0
	}
	return output
}

// picks tells when a string is picked: the highs are all at once much louder
// than they were. What they were stays at its tops for a while, since strings
// that beat against each other come and go too, and next to the whole sound a
// pick is never as faint as a finger that rubs a string.
type picks struct {
	last       float32
	fast, slow float32 // the power of the highs, now and lately
	whole      float32 // the power of everything
	lately     float32 // and the most that it was, forgotten in a while
	since      int     // frames since a string was last hit
	onsets     int     // how many there were
}

func (p *picks) next(sample float32) {
	d := sample - p.last
	p.last = sample
	p.fast += 0.03 * (d*d - p.fast)
	p.whole += 0.003 * (sample*sample - p.whole)
	p.lately = max(p.whole, p.lately*(1-0.0003))
	p.since++
	if p.fast > 4*p.slow+1e-9 && p.fast > 0.0035*p.whole {
		if p.since > Rate/40 || p.onsets == 0 {
			p.onsets++
		}
		p.since = 0
	}
	pace := float32(0.0003)
	if p.fast > p.slow {
		pace = 0.00125
	}
	p.slow += pace * (p.fast - p.slow)
}

// fell tells when strings are muted, which the partials know too late.
func (p *picks) fell() bool { return p.whole < 0.15*p.lately }
