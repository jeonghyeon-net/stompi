package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// strokes tells when strings are struck, also when they are struck again and again
// while they ring, which picks does not hear. A pick first damps a string and then sets it
// free, in all of its overtones at once; strings that beat against each other come and go
// in one band now and in another then. So it is the mean of eight bands, in octaves, that
// has to rise. It runs at half the rate.
type strokes struct {
	waiting float32
	half    bool
	bands   [8]signal.StateVariable
	sums    [9]float32     // of the power in this millisecond, by band and at last of all
	powers  [10][9]float32 // of the last milliseconds
	means   [40]float32    // of the bands, in octaves
	rise    float32        // of their mean over the least of late
	whole   float32        // how loud everything was at most of late
	frames  int
	at      int
	gap     int // milliseconds since the last stroke
	onsets  int // how many there were
}

const strokeFrames = Rate / 2000 // a millisecond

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
	for i := range s.powers {
		for k, power := range s.powers[i] {
			powers[k] += power
		}
	}
	s.whole = max(0.995*s.whole, powers[8])
	var mean float32
	for _, power := range powers[:8] {
		mean += signal.Log2(power+0.008*s.whole+2e-6) / 16
	}
	least := mean
	for _, before := range s.means {
		least = min(least, before)
	}
	s.means[s.at%len(s.means)] = mean
	s.rise = mean - least
	if s.gap++; s.rise > 0.75 && s.gap > 70 {
		s.gap = 0
		s.onsets++
	}
}
