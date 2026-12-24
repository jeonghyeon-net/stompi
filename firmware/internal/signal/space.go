package signal

import "math"

// step is how many frames a space works on at a time. No loop in it is shorter.
const step = 16

// Walls are what makes a space the one that it is.
type Walls struct {
	Paths  [8]float32 // seconds, of the ways on which sound goes round and round
	Smears []float32  // seconds, of the allpasses in front
	Echoes [2][]Echo  // of each side
	Color  [4]Curve   // of all that is heard
	Cross  float32    // how much of each side is heard on the other
}

// Echo is one of those that come before the paths.
type Echo struct{ Seconds, Near, Far float32 } // with its gains to the ear and into the paths

// Loss lets what is above a frequency die sooner by a part of what the lows
// lose, or later by a part below 0.
type Loss struct{ Frequency, Part float32 }

// Tuning is what may be turned while a space sounds.
type Tuning struct {
	Size       float32 // times all ways, up to 1
	Wait       float32 // seconds
	Decay      float32 // seconds in which the lows of the tail fall by 60 dB
	Losses     [3]Loss
	Near, Far  float32 // levels of the echoes and of the tail
	Smear      float32 // gain of the allpasses
	Sway, Rate float32 // seconds by which the paths move, and about how often in one
}

// Space is the tail of a room, or of a machine that makes one: echoes, and
// paths that feed each other without loss through a matrix, after Jot and
// Chaigne, "Digital delay networks for designing artificial reverberators"
// (AES, 1991). Each path loses in every band what the tail loses in its time.
type Space struct {
	walls   *Walls
	now, to Tuning
	past    [2]*Ring
	smears  [2][]*Ring
	echoes  [2][2][]int // frames of those that sound, and of those that come
	placed  [2]float32  // size and wait of the ones that come
	fade    int         // frames until they are all that is heard
	lines   [8]*Ring
	at      [8]float32 // frames that the paths take
	phases  [8]float32 // of their movement
	loop    loop
	color   [2][4]Section
}

// loop is what the paths go through before they feed each other.
type loop struct {
	lows, more [3][8]float32 // the low passes, and how much louder they are than the rest
	gain       [8]float32
	poles      [3]float32
}

const (
	longestWait = 0.4
	longestSway = 0.012
	fading      = 2400 // frames
)

// NewSpace makes one in which nothing sounds yet.
func NewSpace(walls *Walls, tuning Tuning) *Space {
	s := &Space{walls: walls, now: tuning, to: tuning}
	for side, echoes := range walls.Echoes {
		last := float32(0)
		for _, echo := range echoes {
			last = max(last, echo.Seconds)
		}
		s.past[side] = NewRing(int((last + longestWait) * Rate))
		for i := range s.echoes {
			s.echoes[i][side] = make([]int, len(echoes))
		}
		for _, seconds := range walls.Smears {
			s.smears[side] = append(s.smears[side], NewRing(int(seconds*Rate)))
		}
		for i, curve := range walls.Color {
			s.color[side][i].Set(curve)
		}
	}
	s.place()
	s.echoes[0], s.echoes[1] = s.echoes[1], s.echoes[0]
	for i, seconds := range walls.Paths {
		s.lines[i] = NewRing(int((seconds + 2*longestSway) * Rate))
		s.phases[i] = cycle(0.618034 * float32(i))
		s.at[i] = s.way(i)
		s.lose(i)
	}
	return s
}

// Turn goes over to another tuning in some 100 ms.
func (s *Space) Turn(tuning Tuning) { s.to = tuning }

// place works out where the echoes go.
func (s *Space) place() {
	s.placed = [2]float32{s.to.Size, s.to.Wait}
	for side, echoes := range s.walls.Echoes {
		for i, echo := range echoes {
			s.echoes[1][side][i] = int((echo.Seconds*s.to.Size + min(s.to.Wait, longestWait)) * Rate)
		}
	}
}

// way returns how many frames a path takes.
func (s *Space) way(i int) float32 {
	still := max(float32(int(s.walls.Paths[i]*Rate))*s.now.Size, 2*step)
	return still + min(s.now.Sway, longestSway)*Rate*(1+Sine(s.phases[i]))
}

// lose works out what a path loses.
func (s *Space) lose(i int) {
	// at most 15 dB on the way: with more, the slopes of the losses would leave
	// some band none
	octaves := -min(9.965784*s.walls.Paths[i]*s.now.Size/s.now.Decay, 2.5)
	losses := s.now.Losses
	// the highs must lose something too, or they would grow
	losses[2].Part += max(0, -0.98-losses[0].Part-losses[1].Part-losses[2].Part)
	all := octaves
	for j, loss := range losses {
		g := Tan(math.Pi / Rate * min(loss.Frequency, 0.45*Rate))
		s.loop.poles[j] = g / (1 + g)
		more := min(-octaves*loss.Part, 10)
		s.loop.more[j][i] = Exp2(more) - 1
		all -= more
	}
	s.loop.gain[i] = Exp2(all)
}

// follow goes a part of the way to where the knobs are, and says whether there was one.
func (s *Space) follow() bool {
	if s.now == s.to {
		return false
	}
	now, to := &s.now, &s.to
	const fastest = step / Rate / 2 // or the pitch bends
	size := now.Size + min(max(0.01*(to.Size-now.Size), -fastest), fastest)
	away := toward(&now.Decay, to.Decay) + toward(&now.Near, to.Near) + toward(&now.Far, to.Far) +
		toward(&now.Smear, to.Smear) + toward(&now.Sway, to.Sway) + toward(&now.Rate, to.Rate)
	for i := range now.Losses {
		away += toward(&now.Losses[i].Frequency, to.Losses[i].Frequency) + toward(&now.Losses[i].Part, to.Losses[i].Part)
	}
	now.Wait, now.Size = to.Wait, size
	if away == 0 && max(size-to.Size, to.Size-size) < 1e-4 {
		now.Size = to.Size
	}
	return true
}

// toward moves a value to where it should be and returns how many are not there.
func toward(value *float32, to float32) int {
	*value += 0.007 * (to - *value)
	if d := *value - to; max(d, -d) < 1e-4*max(to, -to, 1e-3) {
		*value = to
		return 0
	}
	return 1
}

// cycle leaves of a phase what is between 0 and 1.
func cycle(phase float32) float32 { return phase - float32(int(phase)) }

// Process turns left and right into the space alone.
func (s *Space) Process(left, right []float32) {
	for len(left) > 0 {
		count := min(len(left), step)
		s.play([2][]float32{left[:count], right[:count]})
		left, right = left[count:], right[count:]
	}
}

func (s *Space) play(sides [2][]float32) {
	count := len(sides[0])
	near, far, gain := s.now.Near, s.now.Far, s.now.Smear
	if s.follow() {
		for i := range s.lines {
			s.lose(i)
		}
	}
	var early, late [2][step]float32
	if s.fade == 0 && s.placed != [2]float32{s.to.Size, s.to.Wait} {
		s.place()
		s.fade = fading
	}
	for side, samples := range sides {
		for i, smear := range s.smears[side] {
			frames := int(s.walls.Smears[i] * Rate)
			if gain != s.now.Smear {
				smear.Turn(samples, frames, gain, s.now.Smear, 1)
			} else {
				smear.Allpass(samples, frames, gain, 1)
			}
		}
		s.past[side].Write(samples)
		s.listen(side, 0, early[side][:count], late[side][:count])
		if s.fade > 0 {
			var nearer, farther [step]float32
			s.listen(side, 1, nearer[:count], farther[:count])
			for i := range samples {
				part := 1 - float32(max(s.fade-i-1, 0))/fading
				early[side][i] += part * (nearer[i] - early[side][i])
				late[side][i] += part * (farther[i] - late[side][i])
			}
		}
		for i := range samples {
			part := float32(i+1) / float32(count)
			samples[i] = early[side][i] * (near + part*(s.now.Near-near))
			late[side][i] *= far + part*(s.now.Far-far)
		}
	}
	if s.fade > 0 {
		if s.fade = max(s.fade-count, 0); s.fade == 0 {
			s.echoes[0], s.echoes[1] = s.echoes[1], s.echoes[0]
		}
	}
	s.round(sides, &late, count)
	if cross := s.walls.Cross; cross != 0 {
		for i, left := range sides[0] {
			sides[0][i] += cross * sides[1][i]
			sides[1][i] += cross * left
		}
	}
	for side, samples := range sides {
		color := &s.color[side]
		Filter(samples, &color[0], &color[1], &color[2], &color[3])
	}
	if sum := sides[0][count-1] + sides[1][count-1]; sum-sum != 0 {
		s.Clear()
		clear(sides[0])
		clear(sides[1])
	}
}

// listen adds the echoes of a side to what is heard and to what goes into the paths.
func (s *Space) listen(side, set int, near, far []float32) {
	for i, frames := range s.echoes[set][side] {
		echo := &s.walls.Echoes[side][i]
		if echo.Near != 0 {
			s.past[side].Tap(near, frames, echo.Near)
		}
		if echo.Far != 0 {
			s.past[side].Tap(far, frames, echo.Far)
		}
	}
}

// round lets the sound on all paths go on by some frames. What comes out of one
// goes into the next, which makes a poor matrix a good one.
func (s *Space) round(sides [2][]float32, late *[2][step]float32, count int) {
	var paths [8][step]float32
	for i, line := range s.lines {
		// no two at the same pace
		s.phases[i] = cycle(s.phases[i] + s.now.Rate*(0.6+0.8*cycle(0.755*float32(i)))*float32(count)/Rate)
		to := s.way(i)
		line.Read(paths[i][:count], s.at[i]-float32(count), to-float32(count))
		s.at[i] = to
	}
	s.loop.round(&paths, sides, late)
	for i := range paths {
		s.lines[(i+1)&7].Write(paths[i][:count])
	}
}

// round turns what comes out of the paths into what goes in, and adds it to what
// is heard: the even ones to the left, the odd ones to the right.
func (l *loop) round(paths *[8][step]float32, sides [2][]float32, into *[2][step]float32) {
	fours := len(sides[0]) / 4
	if fours > 0 {
		round(l, paths, &sides[0][0], &sides[1][0], &into[0][0], &into[1][0], fours)
	}
	l.plain(paths, sides, into, 4*fours)
}

// plain does what round does, from a frame on.
func (l *loop) plain(paths *[8][step]float32, sides [2][]float32, into *[2][step]float32, from int) {
	for i := from; i < len(sides[0]); i++ {
		sum := float32(0)
		for c := range paths {
			sides[c&1][i] += paths[c][i] * float32(1-c&2)
			paths[c][i] = l.lost(c, paths[c][i])
			sum += paths[c][i]
		}
		for c := range paths {
			paths[c][i] += into[c&1][i] - 0.25*sum
		}
	}
}

// lost is what the losses leave of a sample on a path.
func (l *loop) lost(path int, v float32) float32 {
	for j := range l.lows {
		rise := l.poles[j] * (v - l.lows[j][path])
		low := l.lows[j][path] + rise
		l.lows[j][path] = low + rise
		v += l.more[j][path] * low
	}
	return v * l.gain[path]
}

// round is in space_arm64.s.
//
//go:noescape
func round(loop *loop, paths *[8][step]float32, left, right, intoLeft, intoRight *float32, fours int)

// Clear forgets all that sounds.
func (s *Space) Clear() {
	for side := range s.past {
		s.past[side].Clear()
		for _, smear := range s.smears[side] {
			smear.Clear()
		}
		for i := range s.color[side] {
			s.color[side][i].state = [2]float32{}
		}
	}
	for _, line := range s.lines {
		line.Clear()
	}
	s.loop.lows = [3][8]float32{}
}
