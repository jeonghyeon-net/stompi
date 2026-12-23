package effect

import (
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "vocoder", Title: "Vocoder", Group: "filter",
		About: "A machine hums chords in the rhythm of your playing",
		New:   func() Block { return newVocoder() },
		Parameters: []Parameter{
			switchKnob("note", "Note", 12, append(slices.Clone(noteNames), "as played")...),
			switchKnob("octave", "Octave", 1, "low", "middle", "high"),
			switchKnob("chord", "Chord", 2, "unison", "octaves", "fifths", "major", "minor", "fourths"),
			{Name: "voice", Title: "Voice", Unit: "semitones", Min: -12, Max: 12, Default: 0},
			timeKnob("release", "Release", 10, 1000, 60),
			percentKnob("breath", "Breath", 0, 15),
			percentKnob("pick", "Pick", 0, 20),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

const voices = 16 // bands, almost half an octave each

// vocoder listens to how loud the guitar is in each of sixteen bands, and makes
// the same bands of a chord of saws as loud, after H. Dudley, "Remaking Speech"
// (1939). The chord stands on a note of choice, or on the one played.
type vocoder struct {
	picks        picks
	melody       melody
	held         float32    // the note played, in semitones above 1 Hz
	other        int        // how often in a row it heard another
	root         float32    // in octaves above 1 Hz
	size         float32    // of the saws
	chord        [4]float32 // the strings above it
	steps        [4]float32
	phases       [8]float32
	noise        drift
	listen       [voices]signal.StateVariable
	sing         [2][voices]signal.StateVariable
	loud         [voices]float32 // squared
	attack       [voices]float32
	even         [voices]float32 // what it sings at
	sung         [voices]float32 // how loud the saws are there, squared
	waiting      float32         // every other frame of what it hears
	voice        glide
	low, high    signal.OnePole
	dull         signal.OnePole // makes the noise fall off as saws do
	breath, pick ease
	long, wet    ease
	ready        bool
}

func newVocoder() *vocoder {
	vocoder := &vocoder{melody: newMelody(), noise: drift{seed: 9}}
	for i := range vocoder.listen {
		frequency := voiceFrequency(i)
		vocoder.listen[i].Tune(2*frequency, voiceQuality) // at half the rate
		vocoder.attack[i] = pace(1.5 + 600/frequency)     // or the waves themselves come through
	}
	vocoder.low.Tune(90)
	vocoder.high.Tune(3000)
	vocoder.dull.Tune(150)
	return vocoder
}

const voiceQuality = 3.5

// voiceFrequency is the middle of a band, from 110 Hz to 7 kHz.
func voiceFrequency(index int) float32 { return 110 * signal.Exp2(6*float32(index)/(voices-1)) }

func (v *vocoder) Process(samples, knobs []float32, _ *Context) {
	note, first := choice(knobs[0], 13), v.voice.aim(signal.Exp2(knobs[3]/12))
	octave, chord := float32(choice(knobs[1], 3)-1), &voiceChords[choice(knobs[2], len(voiceChords))]
	release, quick, beat := pace(knobs[4]/2), pace(8), pace(60)
	pick := knobs[6] / 100 * (9 - knobs[6]/50)
	// what rings on longer is louder
	long := float32(math.Pow(float64(60/knobs[4]), 0.14))
	root := octave + c2 + 2 + float32(note)/12
	if note < 12 { // whose overtones miss those of the guitar
		long *= 1.2
	}
	for i, sample := range samples {
		if note == 12 {
			v.picks.next(sample)
			v.melody.next(sample, v.picks.onsets)
			if i%16 == 0 {
				root = octave + v.semitone()/12
			}
		}
		if !v.ready {
			v.root, v.chord, v.ready = root-0.01, *chord, true
		}
		if v.voice.next() || first {
			first = false
			for b := range v.sing[0] {
				v.sing[0][b].Tune(voiceFrequency(b)*v.voice.frequency(), voiceQuality)
				v.sing[1][b].Follow(&v.sing[0][b])
			}
		}
		v.root += quick * (root - v.root)
		moved := root-v.root > 1e-5 || v.root-root > 1e-5 || v.size == 0
		if moved { // the higher they are, the more of them falls into a band
			v.size = 0.2 * signal.Exp2(0.5*(octaves(110)-v.root))
		}
		var carrier float32
		for j := range v.chord {
			if away := chord[j] - v.chord[j]; moved || away > 1e-4 || away < -1e-4 {
				v.chord[j] += quick * away
				v.steps[j] = signal.Exp2(v.root+v.chord[j]/12) / Rate
			}
			for k := range 2 { // two a few cents apart
				phase := &v.phases[2*j+k]
				step := v.steps[j] * (1 + float32(k)*(0.003-0.006*float32(j%2)))
				if *phase += step; *phase >= 1 {
					*phase--
				}
				carrier += voiceSizes[j] * (1 - 0.7*float32(k)) * saw(*phase, step)
			}
		}
		breath := v.breath.next(knobs[5] / 100)
		hiss, _ := v.dull.Process(2*v.noise.random() - 1)
		carrier = (1-breath)*v.size*carrier + 8*breath*hiss
		_, heard := v.low.Process(sample)
		if v.waiting += heard; i%2 == 1 {
			for b := range v.listen {
				_, band, _ := v.listen[b].Process(0.5 * v.waiting)
				power := band * band
				if power > v.loud[b] {
					v.loud[b] += v.attack[b] * (power - v.loud[b])
				} else {
					v.loud[b] += release * (power - v.loud[b])
				}
			}
			v.waiting = 0
		}
		if i%16 == 0 {
			for b := range v.even {
				airy := 1 - 0.25*breath + breath*float32(b)/voices // breath is brighter than a voice
				v.even[b] = airy * voiceLevels[b] * float32(math.Sqrt(float64(v.loud[b]/max(v.sung[b], voiceFloors[b]))))
			}
		}
		var sum float32
		for b := range v.even {
			_, band, _ := v.sing[0][b].Process(carrier)
			_, band, _ = v.sing[1][b].Process(band)
			v.sung[b] += beat * (band*band - v.sung[b])
			sum += band * v.even[b]
		}
		_, high := v.high.Process(sample)
		wet, dry := even(v.wet.next(knobs[7]))
		samples[i] = dry*sample + wet*soft(v.long.next(long)*sum+v.pick.next(pick)*high)
	}
}

// semitone returns the note played in semitones above 1 Hz. It stays on it while a chord
// that rings bends what it hears: just after a pick another note counts sooner, and the
// next semitone later than any other.
func (v *vocoder) semitone() float32 {
	heard := 12 * signal.Log2(v.melody.note)
	away := max(heard-v.held, v.held-heard)
	if v.other++; away < 0.6 {
		v.other = 0
	}
	patience := Rate / 16 / 16 // 60 ms, as it looks every 16 frames
	if v.melody.since < Rate/8 {
		patience /= 12
	}
	if away < 1.5 {
		patience *= 5
	}
	if v.other > patience {
		v.held = float32(math.Round(float64(heard-12*c2))) + 12*c2
	}
	return v.held
}

// voiceChords are the half steps of the four saws above the note, for each chord. The unison
// is so narrow that it stays in tune.
var voiceChords = [6][4]float32{{0, 0.04, -0.04, 0}, {-12, 0, 12, 24}, {-12, 0, 7, 19}, {0, 4, 7, 16}, {0, 3, 7, 15}, {0, 5, 10, 15}}

// voiceSizes are of the strings of the chord. No two are alike, so that saws which beat
// against each other never cancel.
var voiceSizes = [4]float32{1.8, 0.8, 1.1, 1.4}

// voiceLevels make each band as loud as that of the guitar, the highs a little softer.
// The saws beat against each other and miss some bands, so what they leave there is made
// up for, down to voiceFloors.
var voiceLevels, voiceFloors = func() (levels, floors [voices]float32) {
	for i := range levels {
		octaves := float64(i) * 6 / (voices - 1)
		levels[i] = 0.41 * float32(math.Exp2(-0.15*octaves))
		floors[i] = 0.25 * float32(math.Exp2(-octaves))
	}
	return levels, floors
}()
