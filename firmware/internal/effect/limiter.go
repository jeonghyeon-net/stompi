package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "limiter", Title: "Limiter", Group: "dynamics",
		About: "Presses everything flat against a ceiling that nothing goes over",
		New:   func() Block { return linked(&limiter{free: 1}) },
		Parameters: []Parameter{
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 28},
			{Name: "ceiling", Title: "Ceiling", Unit: "dB", Min: -30, Max: -1, Default: -19},
			{Name: "release", Title: "Release", Unit: "ms", Min: 0.5, Max: 1000, Default: 6, Log: true},
		}})
}

// ahead is how far the limiter looks ahead, in frames: it delays the sound by
// one less, 0.65 ms.
const ahead = 32

// limiter lets nothing past its ceiling. It takes the least gain that any
// frame of those ahead needs, lets it rise at the release, and draws it out
// over the same frames, so that it is there when the peak comes out and does
// not bend the wave.
type limiter struct {
	drive, ceiling ease
	least          [ahead]struct { // the gains that count, rising
		gain float32
		at   int
	}
	from, count int
	now         int
	free        float32
	player      player
	drawn       [ahead]float32 // what sum adds up
	sum         float64
	delay       [2][ahead]float32
	at          [2]int
}

func (l *limiter) gains(gains, left, right, knobs []float32) {
	drive, ceiling := signal.Gain(knobs[0]), signal.Gain(knobs[1])
	// 10 dB in the release, and sooner the deeper it presses
	deep := max(knobs[0]-knobs[1]-19, 0)
	rise := fromDecibels((500 + 0.433*deep*deep*deep) / (knobs[2] * Rate))
	for i := range gains {
		loud := louder(left[i], right[i])
		most := 1 + (l.drive.next(drive)-1)*l.player.next(left[i], right[i])
		need := min(most, l.ceiling.next(ceiling)/max(loud, 1e-6))
		// drop what a lower gain that lasts longer makes needless
		for l.count > 0 && l.least[(l.from+l.count-1)%ahead].gain >= need {
			l.count--
		}
		if l.count > 0 && l.least[l.from].at <= l.now-ahead {
			l.from, l.count = (l.from+1)%ahead, l.count-1
		}
		at := &l.least[(l.from+l.count)%ahead]
		at.gain, at.at = need, l.now
		l.count++
		l.free = min(l.free*rise, most, l.least[l.from].gain)
		slot := &l.drawn[l.now%ahead]
		l.sum += float64(l.free) - float64(*slot)
		*slot = l.free
		l.now++
		gains[i] = float32(l.sum / ahead)
	}
}

func (l *limiter) voice(side int, samples, gains, _ []float32) {
	delay, at := &l.delay[side], l.at[side]
	for i := range samples {
		delay[at] = samples[i]
		at = (at + 1) % ahead
		samples[i] = delay[at] * gains[i]
	}
	l.at[side] = at
}
