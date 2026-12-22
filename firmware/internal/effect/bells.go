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
// piano with tines; three and a half, bells. The sway goes from side to side. The
// strings of a held chord beat against each other, so only a pick strikes, or a note
// that comes up far out of the silence, as when a finger hammers it on.
type bells struct {
	chord      chordVoices
	picks      picks
	onsets     int
	since      int     // ticks since that pick, or since all strings together got louder
	struck     int     // how many bars it has struck
	least      float32 // how loud all strings were at least just before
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
	least          float32 // how loud the string was at least just before
	lately         float32 // and on the whole
	above          int     // ticks for which it has been far louder than that
	rested         int     // and since it was struck
	pitch          circle  // how far the voice goes in a frame, without its shivers
	tine, turn     circle  // a wave at 14 times the pitch, and how far that goes
	level, brisk   float32 // of the tone and of the strike
	room           float32 // for the overtones
	reached, crisp float32 // the levels, rounded off
}

func newBells() *bells { return &bells{chord: newChordVoices()} }

const (
	barTicks = chordRate / chordTick // a second
	answers  = barTicks * 70 / 1000  // how long the strings may answer a pick
	answered = barTicks * 40 / 1000  // and by when at least one has
	hammered = barTicks * 30 / 1000
	calm     = barTicks * 200 / 1000
)

// listen strikes the bars whose strings are heard anew, a tick at a time.
func (b *bells) listen(chord *chordVoices) {
	var all float32
	for k := range chord.voices {
		all += chord.voices[k].level
	}
	b.least = trough(b.least, all)
	if b.since++; b.onsets != b.picks.onsets || all > 1.4*b.least && b.since > calm {
		b.onsets, b.struck, b.since = b.picks.onsets, 0, 0
	}
	loudest := -1
	for k := range b.bars {
		voice, bar := &chord.voices[k], &b.bars[k]
		if b.since == 0 {
			bar.rested = calm
		}
		bar.least = trough(bar.least, voice.level)
		if voice.gain == 0 {
			bar.level, bar.brisk = 0, 0
		}
		pace := float32(0.004)
		if voice.level > bar.lately {
			pace = 0.015
		}
		bar.lately += pace * (voice.level - bar.lately)
		if bar.above++; voice.level < 2*bar.lately || !voice.heard {
			bar.above = 0
		}
		bar.rested++
		if !voice.heard {
			continue
		}
		for _, beside := range [2]int{max(k-1, 0), min(k+1, chordBands-1)} {
			// a string that is bent goes from one to the next
			if other := &b.bars[beside]; !chord.voices[beside].heard && other.level > bar.level {
				bar.level, bar.brisk, bar.rested = other.level, other.brisk, other.rested
			}
		}
		if bar.rested > calm && (b.since < answers && voice.level > 1.41*bar.least || bar.above > hammered) {
			b.strike(bar)
		}
		if loudest < 0 || voice.level > chord.voices[loudest].level {
			loudest = k
		}
	}
	if b.struck == 0 && b.since == answered && loudest >= 0 {
		b.strike(&b.bars[loudest])
	}
}

func (b *bells) strike(bar *bar) {
	bar.level, bar.brisk, bar.rested = 1, 1, 0
	b.struck++
}

// trough is how quiet something was at least in the last 50 ms or so.
func trough(least, now float32) float32 { return min(now, least+0.03*(now-least)) }

// follow takes the pitch of a voice for its tine.
func (b *bar) follow(voice *chordVoice) {
	pace := float32(0.05)
	if voice.age <= chordTick || b.pitch.size() < 0.5 {
		pace = 1
	}
	b.pitch = circle{blend(b.pitch.cosine, voice.turn.cosine, pace), blend(b.pitch.sine, voice.turn.sine, pace)}
	b.pitch = b.pitch.scaled(1 / b.pitch.size())
	two := b.pitch.times(b.pitch)
	four := two.times(two)
	b.turn = four.times(four).times(four.times(two))
	if b.tine.size() < 0.5 {
		b.tine = circled(0)
	}
}

func (b *bells) sing(chord *chordVoices) (left, right float32) {
	sound, level, _ := b.sound.next(choice(b.knobs.second[0], 4))
	if chord.tick == 0 {
		b.listen(chord)
	}
	var sum float32
	for _, k := range chord.playing[:chord.count] {
		voice, bar := &chord.voices[k], &b.bars[k]
		if chord.tick == 0 {
			bar.follow(voice)
			bar.room = min(1, 900/voice.frequency)
		}
		bar.level -= b.decay[0] * bar.level
		bar.brisk -= b.decay[1] * bar.brisk
		bar.reached += 0.03 * (bar.level - bar.reached)
		bar.crisp += 0.03 * (bar.brisk - bar.crisp)
		bar.tine = bar.tine.times(bar.turn).round()
		sum += voice.gain * bar.reached * bar.play(voice, sound, b.hardness*bar.room)
	}
	sum *= 4.4 * level * chord.lift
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
		return one.bent(1.6*hardness*(0.35+0.65*b.crisp)*one.sine) + 0.35*hardness*b.crisp*b.crisp*b.tine.sine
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
