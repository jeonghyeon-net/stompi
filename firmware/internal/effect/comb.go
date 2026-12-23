package effect

import (
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "comb", Title: "Chord Resonator", Group: "filter",
		About: "A harp that strums a chord along with every stroke",
		New:   func() Block { return wide(newComb()) },
		Parameters: []Parameter{
			switchKnob("note", "Note", 12, append(slices.Clone(noteNames), "as played")...),
			switchKnob("octave", "Octave", 1, "low", "middle", "high"),
			switchKnob("chord", "Chord", 2, "unison", "octaves", "fifths", "major", "minor", "fourths"),
			switchKnob("shape", "Shape", 0, "full", "hollow"),
			{Name: "decay", Title: "Decay", Unit: "s", Min: 0.1, Max: 12, Default: 4, Log: true},
			frequencyKnob("damping", "Damping", 1000, 16000, 9000),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// harps are the half steps of the four strings above the note, for each chord. The guitar
// plays the root itself, so the third is there twice, spread wide in major and close in minor.
var harps = [6][4]float32{{0, 0.08, -0.08, 0}, {-12, 0, 12, 24}, {-5, 7, 12, 19}, {0, 7, 16, 28}, {-12, -5, 3, 15}, {0, 5, 10, 15}}

// comb plays the guitar into four tuned strings, which hum a chord: comb filters whose
// feedback goes through a low pass. Every stroke also plucks them, one after the other
// from the lowest and all alike, with a tooth of a saw and some noise, after K. Karplus and
// A. Strong (1983). Hollow turns the feedback over, which leaves the odd harmonics only, as
// in a pipe closed at one end.
// The chord stands on a note of choice or on the one played, and then the pipes
// of the last note ring on while others take the next.
type comb struct {
	pipes   [2]pipes
	at      int // which of them the guitar plays into
	picks   picks
	melody  melody
	other   int // how often in a row it heard another note, every 10 ms
	frames  int
	low     signal.OnePole
	struck  struck
	loud    follower
	waits   bool // a stroke whose note is not known yet
	strum   int  // frames since the strings were plucked
	noise   drift
	soft    signal.OnePole
	wet, in signal.Smooth
}

// pipes hum one chord.
type pipes struct {
	strings [4]resonator
	retune  retune
	root    int // in cents above 1 Hz
	rest    int // frames until they are silent
	sign    float32
}

func newComb() *comb {
	comb := &comb{wet: signal.Smooth{Value: 0.7}, melody: newMelody(), struck: newStruck(), loud: newFollower(), strum: Rate, noise: drift{seed: 5}}
	comb.low.Tune(60)
	comb.soft.Tune(2500)
	comb.loud.times(2, 150)
	for i := range comb.pipes {
		for j := range comb.pipes[i].strings {
			comb.pipes[i].strings[j] = newResonator()
		}
		comb.pipes[i].root = cents(110)
	}
	return comb
}

// lowestRoot is the C below the middle of the piano, in cents above 1 Hz.
const lowestRoot = 8438

// cents returns the root for a pitch, in the octave from there.
func cents(frequency float32) int {
	return lowestRoot + (int(1200*octaves(frequency)+0.5)-lowestRoot+6000)%1200
}

// follow lets the other pipes take over once the guitar holds another note: soon after a
// pick, but late in a chord that rings, whose strings are heard in turn.
func (b *comb) follow() {
	root := cents(b.melody.note)
	way := (root - b.pipes[b.at].root + 1200) % 1200
	if b.melody.fresh || way <= 40 || way >= 1160 {
		b.other = 0
		return
	}
	patience := 40
	if b.melody.since < Rate/4 {
		patience = 3
	}
	if b.other++; b.other > patience {
		b.other = 0
		if !b.waits && b.strum < Rate/3 { // it was mistaken: once more, all four of them
			b.strum = -Rate / 100
		} else {
			b.at = 1 - b.at
		}
		b.pipes[b.at].root = root
	}
}

func (p *pipes) aim(knobs []float32) {
	for i := range p.strings {
		string := &p.strings[i]
		// a high string has its overtones higher too, and would die at once without them
		string.aim(knobs[4], min(knobs[5]*max(string.frequency/300, 1), 20000))
	}
}

// tune tunes the strings to a root with one of all the settings of the three
// other switches.
func (p *pipes) tune(now int) {
	root := float32(now/36)/1200 + float32(now%3)
	p.sign = 1
	if now%36 >= 18 {
		// half as long for the same note, since it takes two ways to come back
		// upright
		p.sign = -1
		root++
	}
	for i, up := range harps[now/3%6] {
		p.strings[i].tune(root + up/12)
	}
}

func (b *comb) ProcessStereo(left, right, knobs []float32, context *Context) {
	b.struck.deaf = context.New
	note := choice(knobs[0], 13)
	if note < 12 {
		b.pipes[b.at].root = lowestRoot + 100*note
	}
	setting := choice(knobs[1], 3) + 3*(choice(knobs[2], 6)+6*choice(knobs[3], 2))
	for i := range b.pipes {
		b.pipes[i].aim(knobs)
	}
	// the longer it rings the more gathers up
	in := 0.15 * float32(math.Sqrt(float64(1-b.pipes[b.at].strings[0].want)))
	rest := int(1.5 * knobs[4] * Rate)
	for i := range left {
		sample := 0.5 * (left[i] + right[i])
		if note == 12 {
			b.picks.next(sample)
			b.melody.next(sample, b.picks.onsets)
			if b.frames++; b.frames%(Rate/100) == 0 {
				b.follow()
			}
		}
		_, x := b.low.Process(sample * b.in.Next(in))
		loud := b.loud.next(sample)
		if b.struck.next(sample) == 0 {
			b.waits = true
		}
		b.strum++
		if since := b.struck.since; b.waits && (note < 12 || since > Rate/20 && b.other == 0 && !b.melody.fresh || since > Rate/7) {
			b.waits, b.strum = false, -Rate/100 // when they are tuned
		}
		scratch, _ := b.soft.Process(2*b.noise.random() - 1)
		var out [2]float32
		for j := range b.pipes {
			pipes := &b.pipes[j]
			now, level, changed := pipes.retune.next(36*pipes.root + setting)
			if changed {
				pipes.tune(now)
				pipes.aim(knobs)
			}
			var into float32
			if j == b.at {
				into, pipes.rest = x, rest
			} else if pipes.rest = max(pipes.rest-1, 0); pipes.rest == 0 {
				continue
			}
			level = curve(level)
			for k := range pipes.strings {
				in, sign := into, pipes.sign
				if part := float32(b.strum-k*Rate/40) / pipes.strings[k].period; j == b.at && part >= 0 && part < 1 {
					// the finger stops the string, pulls it aside and lets it go
					in, sign = in+1.7*loud*(1-2*part+scratch), 0.2*sign
				}
				out[k&1] += level * pipes.strings[k].next(in, sign)
			}
		}
		a, z := out[0]+0.3*out[1], out[1]+0.3*out[0]
		wet := b.wet.Next(knobs[6] / 100)
		left[i] = blend(left[i], 0.85*soft(a), wet)
		right[i] = blend(right[i], 0.85*soft(z), wet)
	}
}
