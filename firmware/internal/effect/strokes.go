package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// strokes tells when strings are struck, also when they are struck again and again
// while they ring, which picks does not hear. A stroke makes the high overtones louder,
// all at once; strings that beat against each other come and go in one band now and in
// another then. So it is the mean of the three highest of eight bands, in octaves, that
// has to rise, or that of all by more, as a dull guitar has few highs. It runs at half
// the rate.
type strokes struct {
	waiting float32
	half    bool
	bands   [8]signal.StateVariable
	sums    [9]float32    // of the power in this millisecond, by band and at last of all
	powers  [5][9]float32 // of the last milliseconds
	loud    ear
	whole   float32 // how loud everything was at most of late
	frames  int
	at      int
	gap     int // milliseconds since the last stroke
	onsets  int // how many there were

	// in quick playing soft strokes between loud ones may count too
	countsSoft bool
	soft       ear
	quick      int     // milliseconds after a loud stroke in which they do
	softGap    int     // milliseconds since the last of any kind
	least      float32 // the level since it fell
	stays      int     // milliseconds for which it has stayed there
}

// ear hears the means of the powers rise above what they were in the last 40 ms, or fall.
type ear struct {
	means [40][2]float32 // of all bands and of the highest, in octaves of power
	at    int
}

const strokeFrames = Rate / 2000 // a millisecond

// strokeRises is by how much each of the means has to rise, 8.5 and 4.2 dB.
var strokeRises = [2]float32{2.8, 1.4}

// strokeFall is by how much the first may fall, 6 dB: no string dies away so fast, so a
// softer note took the place of a loud one.
const strokeFall = 2

// strokeStays is for how many milliseconds it then has to stay.
const strokeStays = 8

func newStrokes() (strokes strokes) {
	frequency := float32(600)
	for k := range strokes.bands {
		strokes.bands[k].Tune(2*frequency, 2.84)
		frequency *= 1.42
	}
	return strokes
}

func (s *strokes) next(sample float32) {
	if s.half = !s.half; s.half {
		s.waiting = sample
		return
	}
	sample = 0.5 * (sample + s.waiting)
	for k := range s.bands {
		_, band, _ := s.bands[k].Process(sample)
		s.sums[k] += band * band
	}
	s.sums[8] += sample * sample
	if s.frames++; s.frames == strokeFrames {
		s.frames = 0
		s.listen()
	}
}

func (s *strokes) listen() {
	s.at++
	s.powers[s.at%len(s.powers)] = s.sums
	s.sums = [9]float32{}
	var powers [9]float32
	last := &s.powers
	for k := range powers {
		powers[k] = last[0][k] + last[1][k] + last[2][k] + last[3][k] + last[4][k]
	}
	s.whole = max(0.995*s.whole, powers[8])
	s.gap++
	s.softGap++
	if rises, _ := s.loud.hears(&powers, 0.004*s.whole); rises && s.gap > 70 {
		if s.quick = 0; s.gap < 600 {
			s.quick = s.gap * 5 / 4
		}
		s.gap, s.softGap = 0, 0
		s.onsets++
	}
	if !s.countsSoft {
		return
	}
	// a softer note rings on after the fall, but one that is choked keeps falling
	rises, falls := s.soft.hears(&powers, 0.00025*s.whole)
	level := s.soft.means[s.soft.at%len(s.soft.means)][0]
	if s.stays++; !falls || level < s.least-0.2 {
		s.least, s.stays = level, 0
	}
	stays := s.stays >= strokeStays && powers[8] > 0.003*s.whole
	if (rises || stays) && s.softGap > 70 && s.gap < s.quick {
		s.softGap = 0
		s.onsets++
	}
}

// hears takes the powers of a millisecond over a floor, and reports what they do.
func (e *ear) hears(powers *[9]float32, floor float32) (rises, falls bool) {
	all, highest := float32(0), float32(0)
	for k, power := range powers[:8] {
		level := signal.Log2(power + floor + 8e-6)
		all += level / 8
		if k > 4 {
			highest += level / 3
		}
	}
	least, most, lowest := all, all, highest
	for i := range e.means {
		least, most, lowest = min(least, e.means[i][0]), max(most, e.means[i][0]), min(lowest, e.means[i][1])
	}
	e.at++
	e.means[e.at%len(e.means)] = [2]float32{all, highest}
	return all-least > strokeRises[0] || highest-lowest > strokeRises[1], most-all > strokeFall
}
