package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "feedback-drive", Title: "Feedback Drive", Group: "drive",
		About: "Long notes bloom into feedback, at any volume",
		New:   newFeedbackDrive,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 50), percentKnob("feedback", "Feedback", 0, 70),
			Parameter{Name: "bloom", Title: "Bloom", Unit: "ms", Min: 100, Max: 5000, Default: 700, Log: true},
			switchKnob("harmonic", "Harmonic", 0, "octave", "fifth", "two octaves", "third"), percentKnob("tone", "Tone", 0, 50))})
}

// feedbackDrive is an amp so loud that the strings begin to sing by themselves. It
// hears the note, and once that is held the overtone that the room picks
// out rises from it and takes over, through the same drive; a new pick shakes it off.
type feedbackDrive struct {
	drive
	coupling   signal.OnePole
	melody     melody
	picks      picks
	onsets     int
	loud       touch
	bloom      float32
	pitch      oscillator
	gain, sing signal.Smooth
	bend       uneven
	body, tone section
}

func newFeedbackDrive() Block {
	return &feedbackDrive{coupling: pole(70, 1), melody: newMelody(), loud: newTouch(0.003, 0.1), pitch: newOscillator(440)}
}

func (f *feedbackDrive) Process(samples, knobs []float32, _ *Context) {
	f.body.aim(signal.Bell, 700, 0.6, 3)
	f.tone.aim(signal.LowPass, turned(knobs[4], 1200, 9000), 0.7071, 0)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	gain, rise := turned(knobs[0], 6, 120), 1000/(knobs[2]*Rate)
	overtone := float32([...]int{2, 3, 4, 5}[choice(knobs[3], 4)])
	for i, v := range samples {
		f.picks.next(v)
		f.melody.next(v, f.picks.onsets)
		loud := f.loud.next(v)
		held := loud / (loud + 0.002)
		if f.picks.onsets != f.onsets {
			f.bloom = max(f.bloom-0.001*f.bloom, 0)
			if f.bloom < 0.02 {
				f.onsets = f.picks.onsets
			}
		} else {
			f.bloom += rise * (held*held - f.bloom)
		}
		sing := f.sing.Next(knobs[1] / 100)
		k := f.gain.Next(gain)
		part := f.bloom * f.bloom * sing
		song := signal.Sine(f.pitch.next(overtone * f.melody.note))
		samples[i] = k*v*(1-0.7*part) + 3*part*held*song
	}
	values := f.up(samples)
	f.bend.process(values, 0.3)
	f.down(samples, values)
	filtered(samples, &f.body, &f.tone)
	f.join(samples, knobs, -23.5)
}
