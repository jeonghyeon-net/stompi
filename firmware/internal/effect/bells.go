package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "bells", Title: "Bell Keys", Group: "pitch",
		About: "Your chords on a glassy electric piano or on bells",
		New:   func() Block { return wide(newBells()) },
		Parameters: []Parameter{
			switchKnob("sound", "Sound", 0, "electric piano", "bells", "wood", "glass"),
			percentKnob("hardness", "Hardness", 0, 50),
			timeKnob("decay", "Decay", 80, 6000, 1500),
			percentKnob("sway", "Sway", 0, 35),
			{Name: "rate", Title: "Sway rate", Unit: "Hz", Min: 0.3, Max: 12, Default: 4.5, Log: true},
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// bells strike a metal bar for each note of a chord: a sine whose phase another one
// bends, less and less as it rings, so that a bright strike turns into a pure tone:
// "The Synthesis of Complex Audio Spectra by Means of Frequency
// Modulation" (1973). How the pitches of the two compare makes the sound: alike, a
// piano with tines; three and a half, bells. The sway goes from side to side.
type bells struct {
	chord      chordVoices
	picks      picks
	sound      retune
	bars       [chordBands]bar
	hardness   float32
	decay      [2]float32 // of the tone and of the strike, a frame
	oscillator signal.Oscillator
	sway       [2]slide
	dry        slide
	knobs      eased
}

// bar is what rings for a voice.
type bar struct {
	before         float32 // how loud the string was lately
	struck         float32
	level, brisk   float32 // of the tone and of the strike
	room           float32 // for the overtones
	reached, crisp float32 // the levels, rounded off
}

func newBells() *bells { return &bells{chord: newChordVoices()} }

func (b *bells) sing(chord *chordVoices) (left, right float32) {
	sound, level, _ := b.sound.next(choice(b.knobs.second[0], 4))
	var sum float32
	for _, k := range chord.playing[:chord.count] {
		voice, bar := &chord.voices[k], &b.bars[k]
		if chord.tick == 0 {
			if voice.age < chordTick {
				bar.before = 0
			}
			more := float32(1.3) // louder than before, it is struck again
			if b.picks.gap < Rate/12 {
				more = 1.06
			}
			if voice.level > more*bar.before {
				bar.level, bar.brisk, bar.before = 1, 1, voice.level
			}
			bar.before += 0.03 * (voice.level - bar.before)
			bar.room = min(1, 900/voice.frequency)
		}
		bar.level -= b.decay[0] * bar.level
		bar.brisk -= b.decay[1] * bar.brisk
		bar.reached += 0.03 * (bar.level - bar.reached)
		bar.crisp += 0.03 * (bar.brisk - bar.crisp)
		sum += voice.gain * bar.reached * bar.play(voice, sound, b.hardness*bar.room)
	}
	sum *= 4 * level * chord.lift
	return sum, sum
}

// bent is the sine of a wave whose phase is off by an angle of up to 6. The turn by a
// quarter of that, taken four times, is cheaper than a sine and a cosine.
func (c circle) bent(angle float32) float32 {
	angle *= 0.25
	square := angle * angle
	turn := circle{1 - square*(1.0/2-square*(1.0/24-square*(1.0/720))), angle * (1 - square*(1.0/6-square*(1.0/120-square*(1.0/5040))))}
	turn = turn.times(turn)
	return c.times(turn.times(turn)).sine
}

func (b *bar) play(voice *chordVoice, sound int, hardness float32) float32 {
	one := voice.wave
	two := one.times(one)
	four := two.times(two)
	switch sound {
	case 0:
		tine := four.times(four).times(four.times(two)) // 14 times the pitch
		return one.bent(1.6*hardness*(0.35+0.65*b.crisp)*one.sine) + 0.35*hardness*b.crisp*b.crisp*tine.sine
	case 1:
		clang := four.times(two).times(voice.half)
		return one.bent(3*hardness*(0.2+0.8*b.crisp)*two.times(one).times(voice.half).sine) + 0.25*hardness*b.crisp*clang.sine
	case 2:
		return b.crisp * (one.bent(2.5*hardness*b.crisp*b.crisp*four.sine) + 0.3*four.sine*b.crisp)
	}
	return 0.8*two.bent(2.2*hardness*(0.4+0.6*b.crisp)*four.times(voice.half).sine) + 0.35*one.sine
}

func (b *bells) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(5, 120, 0.4)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := b.knobs.span(knobs)
		b.hardness = 0.1 + 1.6*smoothed[1]/100
		b.decay = [2]float32{1000 / (smoothed[2] * chordRate), 1000 / ((60 + 0.25*smoothed[2]) * chordRate)}
		phase := b.oscillator.Next(smoothed[4] * float32(count))
		for s := range b.sway {
			b.sway[s].to(1-0.9*smoothed[3]/100*(0.5+0.5*signal.Sine(phase+0.5*float32(s))), count)
		}
		b.dry.to(smoothed[5]/100, count)
		output := right[:count]
		for i, v := range left[:count] {
			in := 0.5 * (v + output[i])
			b.picks.next(in)
			y, _ := b.chord.next(in, &touch, b)
			dry := b.dry.next()
			left[i] = dry*v + b.sway[0].next()*y
			output[i] = dry*output[i] + b.sway[1].next()*y
		}
		left, right = left[count:], right[count:]
	}
}
