package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "bells", Title: "Bell Keys", Group: "pitch",
		About: "Your chords on a glassy electric piano or on bells",
		New:   func() Block { return wide(newBells()) },
		Parameters: []Parameter{
			switchKnob("sound", "Sound", 0, "electric piano", "bells", "wood", "glass"),
			percentKnob("hardness", "Hardness", 0, 50),
			timeKnob("decay", "Decay", 80, 6000, 1500),
			percentKnob("sway", "Sway", 0, 65),
			{Name: "rate", Title: "Sway rate", Unit: "Hz", Min: 0.3, Max: 12, Default: 4.5, Log: true},
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// bells strike a metal bar for each note of a chord: a sine whose phase another one
// bends, less and less as it rings, so that a bright strike turns into a pure tone:
// "The Synthesis of Complex Audio Spectra by Means of Frequency
// Modulation" (1973). How the pitches of the two compare makes the sound: alike, a
// piano with tines; three and a half, bells. The sway goes from side to side. A
// pick strikes every string that sounds, and so does a finger that hammers one on.
type bells struct {
	chord      chordVoices
	strokes    strokes
	onsets     int
	since      int // ticks since that pick
	sound      retune
	bars       [chordBands]bar
	hardness   float32
	decay      [2]float32 // of the tone and of the strike, a frame
	level      float32    // which makes up for a short one
	oscillator signal.Oscillator
	sway       [2]slide
	dry        slide
	knobs      eased
}

// bar is what rings for a voice.
type bar struct {
	lately         float32 // how loud the string was on the whole
	above          int     // ticks for which it has been far louder than that
	rested         int     // and since it was struck
	due            bool    // it is struck as soon as its string is heard
	before, least  float32 // how loud that was at the pick, and at least since then
	level, brisk   float32 // of the tone and of the strike
	room           float32 // for the overtones
	reached, crisp float32 // the levels, rounded off
	pitch          circle  // how far the voice goes in a frame, without its shivers
	sure           int     // ticks for which that has stayed the same
	silent         bool    // the tine waits for it
	tine, turn     circle  // a wave at 14 times the pitch, and how far that goes
	ping           float32 // its level
}

func newBells() *bells { return &bells{chord: newChordVoices(), strokes: newStrokes()} }

const (
	barTicks  = chordRate / chordTick // a second
	answers   = barTicks * 70 / 1000  // how long the strings may answer a pick
	hammered  = barTicks * 30 / 1000
	sustained = barTicks * 25 / 1000
	calm      = barTicks * 200 / 1000
	unsure    = barTicks * 8 / 1000 // while the pick is still on the string
	certain   = barTicks * 6 / 1000
)

// listen strikes the bars whose strings are heard when a pick strikes, a tick at a time.
func (b *bells) listen(chord *chordVoices) {
	b.since++
	picked := b.onsets != b.strokes.onsets
	if picked {
		b.onsets, b.since = b.strokes.onsets, 0
	}
	for k := range b.bars {
		voice, bar := &chord.voices[k], &b.bars[k]
		if bar.due = bar.due && b.since < answers; picked {
			bar.due, bar.before, bar.least, bar.silent, bar.sure = true, voice.level, voice.level, true, -unsure
		}
		bar.least = min(bar.least, voice.level)
		if voice.gain == 0 {
			bar.level, bar.brisk, bar.ping = 0, 0, 0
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
		// what only dies away is a string that is let go
		rings := voice.level > 1.2*bar.least || b.since > sustained && voice.level > 0.6*bar.before
		if bar.due && rings || bar.rested > calm && bar.above > hammered {
			bar.level, bar.brisk, bar.rested, bar.due, bar.silent = 1, 1, 0, false, true
		}
	}
}

// follow finds the semitone of a voice for its tine, which is not struck before that is
// sure: so high up a glide would be heard far better than in the tone.
func (b *bar) follow(voice *chordVoice) {
	if voice.age <= chordTick || b.pitch.size() < 0.5 {
		b.pitch, b.sure = voice.turn, 0
	}
	off := b.pitch.cosine*voice.turn.sine - b.pitch.sine*voice.turn.cosine
	if b.sure++; max(off, -off) > 0.015*b.pitch.sine {
		b.sure = 0
	}
	b.pitch = circle{blend(b.pitch.cosine, voice.turn.cosine, 0.15), blend(b.pitch.sine, voice.turn.sine, 0.15)}
	b.pitch = b.pitch.scaled(1 / b.pitch.size())
	if b.silent && b.sure > certain {
		note := math.Round(12 * math.Log2(math.Atan2(float64(b.pitch.sine), float64(b.pitch.cosine))*chordRate/(2*math.Pi*440)))
		b.turn = circled(14 * 2 * math.Pi * 440 / chordRate * math.Exp2(note/12))
		b.tine, b.ping, b.silent = circled(0), b.brisk, false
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
			// what is only an overtone of another string has none of its own
			own := min(1, 2.2*voice.own)
			bar.room = min(1, 900/voice.frequency) * own * own
		}
		bar.level -= b.decay[0] * bar.level
		bar.brisk -= b.decay[1] * bar.brisk
		if bar.silent {
			bar.ping -= 0.01 * bar.ping
		} else {
			bar.ping -= 2 * b.decay[1] * bar.ping
		}
		bar.reached += 0.03 * (bar.level - bar.reached)
		bar.crisp += 0.03 * (bar.brisk - bar.crisp)
		bar.tine = bar.tine.times(bar.turn).round()
		sum += voice.gain * bar.reached * bar.play(voice, sound, b.hardness*bar.room)
	}
	sum *= b.level * level * [4]float32{4.1, 3, 4.3, 3.6}[sound] * chord.lift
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
		return one.bent(1.6*hardness*(0.35+0.65*b.crisp)*one.sine) + 0.35*hardness*b.ping*b.tine.sine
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
		b.level = (1 + 60/smoothed[2]) * (1 + 0.6*smoothed[3]/100)
		b.decay = [2]float32{1000 / (smoothed[2] * chordRate), 1000 / ((60 + 0.25*smoothed[2]) * chordRate)}
		phase := b.oscillator.Next(smoothed[4] * float32(count))
		for s := range b.sway {
			b.sway[s].to(1-0.95*smoothed[3]/100*(0.5+0.5*signal.Sine(phase+0.5*float32(s))), count)
		}
		b.dry.to(smoothed[5]/100, count)
		output := right[:count]
		for i, v := range left[:count] {
			in := 0.5 * (v + output[i])
			b.strokes.next(in)
			y, _ := b.chord.next(in, &touch, b)
			dry := b.dry.next()
			left[i] = dry*v + b.sway[0].next()*y
			output[i] = dry*output[i] + b.sway[1].next()*y
		}
		left, right = left[count:], right[count:]
	}
}
