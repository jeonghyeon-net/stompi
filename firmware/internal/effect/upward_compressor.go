package effect

func init() {
	gain := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -18, Max: 12, Default: normal}
	}
	register(&Kind{Name: "upward-compressor", Title: "Upward Compressor", Group: "dynamics",
		About: "Turns notes inside out: their quiet ends and overtones grow louder",
		New:   func() Block { return wide(&upward{}) },
		Parameters: []Parameter{
			percentKnob("lift", "Lift", 0, 80),
			percentKnob("squeeze", "Squeeze", 0, 70),
			timeKnob("speed", "Speed", 10, 1500, 90),
			gain("low", "Low", -2), gain("middle", "Middle", 5), gain("high", "High", 3),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// upward turns up what is quiet instead of what is loud down, in three bands, further
// than it is quiet, so that a note turns inside out: it is held down when it is struck
// and grows as it dies, with all its overtones.
type upward struct {
	sides              [2]threeBand
	ready              bool
	peaks              [3]float32 // dB
	whole              float32    // of all bands
	turned             [3]float32 // dB
	gains              [3]ease
	lift, squeeze, wet ease
	player             player
}

// upwardLevels are where the bands of a guitar stand while it plays, in dB.
var upwardLevels = [3]float32{-28, -28, -34}

func (u *upward) ProcessStereo(left, right, knobs []float32, _ *Context) {
	if !u.ready {
		u.sides[0].tune(180, 2000)
		u.sides[1].tune(180, 2000)
		u.ready = true
	}
	// slow speeds let the tail bloom late, and no band moves faster than its waves
	slow, up, down := pace(35), pace(max(knobs[2]/8, 4)), pace(4)
	releases := [3]float32{pace(max(knobs[2], 30)), pace(max(knobs[2], 15)), pace(knobs[2])}
	for i := range left {
		parts := [2][3]float32{u.sides[0].parts(left[i]), u.sides[1].parts(right[i])}
		lift, squeeze := u.lift.next(1.5*knobs[0]/100), u.squeeze.next(1.1*knobs[1]/100)
		playing, wet := min(max((ride(&u.whole, louder(left[i], right[i]), slow)+58)/12, 0), 1), u.wet.next(knobs[6]/100)*u.player.next(left[i], right[i])
		var out [2]float32
		for b := range u.peaks {
			level := ride(&u.peaks[b], louder(parts[0][b], parts[1][b]), releases[b])
			away := upwardLevels[b] - level
			if away > 0 {
				away = lift * playing * min(away, 26) * min(max((level+82)/24, 0), 1)
			} else {
				away *= squeeze
			}
			smooth := up
			if away < u.turned[b] {
				smooth = down
			}
			u.turned[b] += smooth * (away - u.turned[b])
			u.turned[b] = min(u.turned[b], max(-14-level, 0)) // no pick meets a gain still up
			gain := fromDecibels(u.turned[b] + u.gains[b].next(knobs[3+b]))
			out[0] += gain * parts[0][b]
			out[1] += gain * parts[1][b]
		}
		left[i] = blend(parts[0][0]+parts[0][1]+parts[0][2], soft(out[0]), wet)
		right[i] = blend(parts[1][0]+parts[1][1]+parts[1][2], soft(out[1]), wet)
	}
}
