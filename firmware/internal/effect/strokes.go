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
	sums    [9]float32     // of the power in this millisecond, by band and at last of all
	powers  [5][9]float32  // of the last milliseconds
	means   [40][2]float32 // of all bands and of the highest, in octaves of power
	whole   float32        // how loud everything was at most of late
	frames  int
	at      int
	gap     int // milliseconds since the last stroke
	onsets  int // how many there were
}

const strokeFrames = Rate / 2000 // a millisecond

// strokeRises is by how much each of the means has to rise, 8.5 and 4.2 dB.
var strokeRises = [2]float32{2.8, 1.4}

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
	var means [2]float32
	for k, power := range powers[:8] {
		level := signal.Log2(power + 0.004*s.whole + 8e-6)
		means[0] += level / 8
		if k > 4 {
			means[1] += level / 3
		}
	}
	least := means
	for i := range s.means {
		least[0], least[1] = min(least[0], s.means[i][0]), min(least[1], s.means[i][1])
	}
	s.means[s.at%len(s.means)] = means
	if s.gap++; s.gap > 70 && (means[0]-least[0] > strokeRises[0] || means[1]-least[1] > strokeRises[1]) {
		s.gap = 0
		s.onsets++
	}
}
