package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := driveParameters(percentKnob("drive", "Drive", 0, 50), percentKnob("presence", "Presence", 0, 38),
		percentKnob("bass", "Bass", 0, 50), percentKnob("treble", "Treble", 0, 50))
	parameters[len(parameters)-1].Default = 80
	register(&Kind{Name: "bass-driver", Title: "Bass Driver", Group: "drive",
		About: "A miked stack in a box, with a hollow middle and a hard edge",
		New:   newBassDriver, Parameters: parameters})
}

// bassDriver notches 750 Hz out, drives all of it and the presence apart into
// chips that clip hard, and sounds like a speaker by two humps about 100 Hz and
// 2.5 kHz, which the bass and the treble turn.
type bassDriver struct {
	drive
	notch, hollow, low, high, speaker section
	rumble, warm                      signal.OnePole
	edge                              signal.OnePole
	gain, presence                    signal.Smooth
	clip                              signal.Clip
}

func newBassDriver() Block {
	return &bassDriver{rumble: pole(35, 1), warm: pole(2200, 1), edge: pole(1500, 1)}
}

func (b *bassDriver) Process(samples, knobs []float32, _ *Context) {
	b.notch.aim(signal.Bell, 750, 0.6, -16)
	b.hollow.aim(signal.Bell, 550, 0.5, -14)
	b.low.aim(signal.Bell, 85, 0.7, 7+0.28*(knobs[2]-50))
	b.high.aim(signal.Bell, 2800, 0.9, 9+0.28*(knobs[3]-50))
	b.speaker.aim(signal.LowPass, 4500, 0.8, 0)
	b.part(samples, knobs)
	b.rumble.HighPass(samples)
	filtered(samples, &b.notch)
	gain, presence := turned(knobs[0], 3, 200), turned(knobs[1], 12, 400)
	for i, value := range samples {
		warm, _ := b.warm.Process(value)
		_, edge := b.edge.Process(value)
		samples[i] = b.gain.Next(gain)*warm + b.presence.Next(presence)*edge
	}
	values := b.up(samples)
	b.clip.Process(values)
	b.down(samples, values)
	filtered(samples, &b.hollow, &b.low, &b.high, &b.speaker)
	b.join(samples, knobs, -20.4+0.06*(50-knobs[0])-0.1*(knobs[2]-50)-0.05*(knobs[3]-50))
}
