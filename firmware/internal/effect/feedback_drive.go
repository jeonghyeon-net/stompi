package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "feedback-drive", Title: "Feedback Drive", Group: "drive",
		About: "Long notes bloom into feedback, at any volume",
		New:   newFeedbackDrive,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 60), percentKnob("feedback", "Feedback", 0, 80),
			Parameter{Name: "bloom", Title: "Bloom", Unit: "ms", Min: 50, Max: 5000, Default: 350, Log: true},
			switchKnob("harmonic", "Harmonic", 1, "low", "middle", "high", "highest"), percentKnob("tone", "Tone", 0, 66))})
}

// feedbackDrive is an amp so loud that the strings begin to sing by themselves. One of
// the partials that the guitar has, near where the room answers, grows while it is held
// and goes through the same drive. It is locked to that very partial, so that it
// is in tune with every chord and follows a bend, and it lets go with the next pick
// or a hand on the strings.
type feedbackDrive struct {
	drive
	coupling      signal.OnePole
	overtones     overtones
	picks         picks
	onsets, since int // the picks so far, and frames since the last
	loud, late    touch
	quick         signal.Envelope
	before        float32 // how loud it was before the last pick
	held          float32 // 1 while the strings ring
	bloom         float32
	note          float32 // Hz, that it sings, or 0
	lost          int     // for how many looks the guitar has not had it
	song          signal.Spin
	cosine, sine  float32 // what the guitar has of it
	gain, sing    signal.Smooth
	bend          uneven
	bite, body    section
	tone          section
}

func newFeedbackDrive() Block {
	feedback := &feedbackDrive{coupling: pole(45, 1), overtones: newOvertones(), loud: newTouch(0.003, 0.1), late: newTouch(0.003, 0.15)}
	feedback.quick.Times(0.001, 0.02)
	return feedback
}

func (f *feedbackDrive) Process(samples, knobs []float32, _ *Context) {
	f.bite.aim(signal.Bell, 2000, 0.8, 6)
	f.body.aim(signal.LowShelf, 200, 0.7071, 4)
	f.tone.aim(signal.LowPass, turned(knobs[4], 1200, 9000), 0.7071, 0)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	gain, rise := turned(knobs[0], 6, 120), 1000/(knobs[2]*Rate)
	near := [...]float32{300, 480, 820, 1300}[choice(knobs[3], 4)]
	// the song goes a little faster or slower until it swings with the string
	f.song.Tune(f.note - f.sine/(max(f.sine, -f.sine)+max(f.cosine, -f.cosine)+1e-6))
	for i, v := range samples {
		f.picks.next(v)
		loud := f.loud.next(v)
		f.follow(loud, f.late.next(v), f.quick.Next(v))
		if f.overtones.next(v) {
			f.look(near)
		}
		if f.note == 0 {
			f.bloom -= 0.003 * f.bloom
		} else if f.lost > 4 {
			f.bloom -= 0.00006 * f.bloom
		} else {
			f.bloom += rise * (f.held - f.bloom)
		}
		f.song.Next()
		f.cosine += 0.0006 * (v*f.song.Cosine - f.cosine)
		f.sine += 0.0006 * (v*f.song.Sine - f.sine)
		part := f.bloom * f.held * f.sing.Next(0.02*knobs[1])
		samples[i] = f.gain.Next(gain) * (v + part*loud*f.song.Cosine)
	}
	values := f.up(samples)
	f.bend.process(values, 0.8)
	f.down(samples, values)
	filtered(samples, &f.bite, &f.body, &f.tone)
	f.join(samples, knobs, -21.2)
}

// follow hears a pick, and whether the strings ring on.
func (f *feedbackDrive) follow(loud, late, quick float32) {
	f.since++
	if f.onsets != f.picks.onsets {
		f.onsets, f.since, f.before = f.picks.onsets, 0, loud
	}
	if f.since == Rate/40 && quick > 1.2*f.before { // more than a finger that rubs
		f.note = 0
	}
	target := float32(0)
	if quick > 0.2*late && quick > 0.0005 {
		target = 1
	}
	f.held += 0.006 * (target - f.held)
}

// look settles on a partial soon after a pick, and stays with it for as long as the
// guitar has it.
func (f *feedbackDrive) look(near float32) {
	if f.note == 0 || f.lost > 4 && f.bloom < 0.05 {
		if f.since > Rate/10 && f.bloom < 0.05 {
			f.note, f.lost = f.overtones.strongest(near, 1), 0
		}
		return
	}
	if heard := f.overtones.strongest(f.note, 60); heard > 0.965*f.note && heard < 1.035*f.note {
		f.note += 0.4 * (heard - f.note)
		f.lost = 0
	} else {
		f.lost++
	}
}

// overtones hears what the strings are made of, from the last 170 ms.
type overtones struct {
	filter          [2]signal.StateVariable
	past            [2 * overtonesSize]float32
	at, frames      int
	transform       *signal.Transform
	frame, spectrum []float32
	power           [overtonesHigh + 2]float32 // log2, of each bin
}

const (
	overtonesEvery = 8 // frames to one of its copy
	overtonesSize  = 1024
	overtonesBin   = float32(Rate) / overtonesEvery / overtonesSize // Hz
	overtonesLow   = 230 * overtonesEvery * overtonesSize / Rate
	overtonesHigh  = 1400 * overtonesEvery * overtonesSize / Rate
)

func newOvertones() overtones {
	overtones := overtones{transform: signal.NewTransform(overtonesSize), frame: make([]float32, overtonesSize), spectrum: make([]float32, overtonesSize)}
	overtones.filter[0].Tune(1600, 0.541)
	overtones.filter[1].Tune(1600, 1.307)
	return overtones
}

// next takes a frame, and reports whether it has just listened.
func (o *overtones) next(sample float32) bool {
	sample, _, _ = o.filter[0].Process(sample)
	sample, _, _ = o.filter[1].Process(sample)
	if o.frames++; o.frames%overtonesEvery != 0 {
		return false
	}
	o.at = (o.at + 1) % overtonesSize
	o.past[o.at], o.past[o.at+overtonesSize] = sample, sample
	if o.at%(overtonesSize/8) != 0 {
		return false
	}
	for i, v := range o.past[o.at+1:][:overtonesSize] {
		o.frame[i] = v * (1 - signal.Sine(float32(i)/overtonesSize+0.25))
	}
	o.transform.Forward(o.spectrum, o.frame)
	for bin := overtonesLow - 1; bin < len(o.power); bin++ {
		at := bin&^3<<1 | bin&3 // as the transform keeps its bins
		real, imaginary := o.spectrum[at], o.spectrum[at+4]
		o.power[bin] = signal.Log2(real*real + imaginary*imaginary + 1e-9)
	}
	return true
}

// strongest returns the partial that stands out most near a frequency, or 0. The narrower,
// the less it takes one from afar.
func (o *overtones) strongest(near, narrow float32) float32 {
	var note float32
	most := float32(-10) // log2 of the least that counts
	for bin := overtonesLow; bin <= overtonesHigh; bin++ {
		before, now, after := o.power[bin-1], o.power[bin], o.power[bin+1]
		if now < before || now <= after {
			continue
		}
		at := (float32(bin) + vertex(-before, -now, -after)) * overtonesBin
		away := signal.Log2(at / near)
		if power := now - 8*narrow*away*away; power > most {
			most, note = power, at
		}
	}
	return note
}
