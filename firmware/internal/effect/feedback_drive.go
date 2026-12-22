package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "feedback-drive", Title: "Feedback Drive", Group: "drive",
		About: "Long notes bloom into feedback, at any volume",
		New:   newFeedbackDrive,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 50), percentKnob("feedback", "Feedback", 0, 62),
			Parameter{Name: "bloom", Title: "Bloom", Unit: "ms", Min: 100, Max: 5000, Default: 500, Log: true},
			switchKnob("harmonic", "Harmonic", 0, "octave", "fifth", "two octaves", "third"), percentKnob("tone", "Tone", 0, 66))})
}

// feedbackDrive is an amp so loud that the strings begin to sing by themselves. An
// overtone of the note, as high as rooms like it, goes round in a loop that rings at it
// alone, starts from what the guitar itself has there, and goes through the same
// drive. It rises while the note is held, follows a bend, and lets go
// with the next pick or a hand on the strings.
type feedbackDrive struct {
	drive
	coupling     signal.OnePole
	melody       melody
	picks        picks
	onsets, pick int // frames since the last pick
	since, other int // frames since the note began, and with another in its place
	loud         touch
	quick        signal.Envelope
	before, most float32 // how loud it was before the last pick, and at most since
	held         float32 // 1 while the note is there
	bloom, song  float32
	note         float32 // Hz, that it sings to, or 0 before it knows
	loop         signal.StateVariable
	gain, sing   signal.Smooth
	bend         uneven
	body, tone   section
}

func newFeedbackDrive() Block {
	feedback := &feedbackDrive{coupling: pole(70, 1), melody: newMelody(), loud: newTouch(0.003, 0.1)}
	feedback.quick.Times(0.001, 0.02)
	return feedback
}

func (f *feedbackDrive) Process(samples, knobs []float32, _ *Context) {
	f.body.aim(signal.Bell, 700, 0.6, 3)
	f.tone.aim(signal.LowPass, turned(knobs[4], 1200, 9000), 0.7071, 0)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	gain, rise := turned(knobs[0], 6, 120), 1000/(knobs[2]*Rate)
	overtone := float32([...]int{2, 3, 4, 5}[choice(knobs[3], 4)])
	if f.note > 0 {
		pitch := overtone * f.note
		for pitch < 150*overtone {
			pitch *= 2
		}
		for pitch > 2000 {
			pitch /= 2
		}
		f.loop.Tune(pitch, 25)
	}
	for i, v := range samples {
		f.picks.next(v)
		f.melody.next(v, f.picks.onsets)
		loud := f.loud.next(v)
		f.follow(loud, f.quick.Next(v))
		if f.note == 0 {
			f.bloom -= 0.003 * f.bloom
		} else {
			f.bloom += rise * (f.held - f.bloom)
		}
		even := v / (loud + 0.001)
		_, band, _ := f.loop.Process(0.1*(even+max(even, 0)) + 1.5*f.song)
		f.song = signal.Tanh(band / 25)
		part := f.bloom * f.held * f.sing.Next(knobs[1]/100)
		samples[i] = f.gain.Next(gain)*v*(1-0.3*part) + 4.2*part*loud/(loud+0.045)*f.song
	}
	values := f.up(samples)
	f.bend.process(values, 0.3)
	f.down(samples, values)
	filtered(samples, &f.body, &f.tone)
	f.join(samples, knobs, -24.5)
}

// follow settles on a note soon after its pick and stays with it, whatever the
// strings of a chord have in common as they fade, but for a bend or a clear new note.
func (f *feedbackDrive) follow(loud, quick float32) {
	f.since++
	f.pick++
	if f.onsets != f.picks.onsets {
		f.onsets, f.pick, f.before = f.picks.onsets, 0, loud
	}
	if f.pick < Rate/30 && quick > 1.5*f.before { // more than a finger that rubs
		f.pick, f.since, f.note, f.most = Rate, 0, 0, 0
	}
	f.most = max(f.most, loud)
	target := float32(0)
	if quick > 0.06*f.most && quick > 0.001 {
		target = 1
	}
	f.held += 0.003 * (target - f.held)
	heard := f.melody.note
	switch away := heard / f.note; {
	case f.note == 0:
		if f.since > Rate/20 && !f.melody.fresh && f.bloom < 0.05 {
			f.note = heard
		}
	case f.since < Rate/7: // not beyond doubt yet
		f.note = heard
	case away > 0.97 && away < 1.03:
		f.note += 0.001 * (heard - f.note)
		f.other = 0
	case f.melody.sure && !f.melody.chord && f.melody.least < 0.02 && away > 0.55:
		if f.other++; f.other > Rate/20 {
			f.note, f.since, f.other = 0, 0, 0
		}
	default:
		f.other = 0
	}
}
