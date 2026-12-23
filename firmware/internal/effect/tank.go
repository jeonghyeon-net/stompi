package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// slab is how many frames the reverbs work on at a time. No loop in them is
// shorter, so each step runs over a whole block at once, which is what makes
// them cheap.
const slab = 32

// A tank is what rings in a reverb: eight lines that feed each other through
// a Hadamard matrix, after Signalsmith Audio's "Let's Write A Reverb" (MIT):
// https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/
// An allpass in each line makes the echoes dense soon. The left side goes in
// and comes out at the even lines, the right side at the odd ones.
type tank struct {
	lines   [8]*signal.Ring
	smears  [8]*signal.Ring
	lengths [8]float32 // frames, at a size of 1
	at      [8]float32 // frames, of the lines as they move
	smear   [8]int
	size    float32
	sweep   float32
	network signal.Network
	outputs [8][slab]float32 // what comes out of the lines
	tuning
	level float32
}

// tuning is what the knobs make of a tank.
type tuning struct {
	size  float32 // times the lengths of its lines, up to 1
	decay float32 // seconds to fall by 60 dB
	bass  float32 // times the decay that the lows take
	damp  float32 // Hz above which the highs die sooner
	depth float32 // frames that the lines move by
	rate  float32 // Hz, about
	blur  float32 // gain of the allpasses
}

const deepest = 0.006 * Rate // of the tuning's depth

// scatter returns so many numbers from least to most, spread evenly in ratio with
// some chance, always the same for a seed.
func scatter(count int, least, most float32, seed uint32) []float32 {
	all := make([]float32, count)
	for i := range all {
		seed = seed*1664525 + 1013904223
		at := (float32(i) + 0.7*float32(seed>>8)/(1<<24)) / float32(count)
		all[i] = least * hertz(at*octaves(most/least))
	}
	return all
}

// newTank makes a tank with lines between two lengths in milliseconds.
func newTank(shortest, longest float32) *tank {
	tank := &tank{}
	// neighbors in length go to different sides
	for i, milliseconds := range scatter(8, shortest, longest, 7) {
		c := i * 3 % 8
		tank.lengths[c] = milliseconds * Rate / 1000
		tank.lines[c] = signal.NewRing(int(tank.lengths[c] + 2*deepest))
	}
	for c, milliseconds := range scatter(8, 1.7, min(9, shortest/2), 11) {
		tank.smear[c] = int(milliseconds * Rate / 1000)
		tank.smears[c] = signal.NewRing(tank.smear[c])
	}
	return tank
}

// read takes the next frames out of the lines, into outputs.
func (t *tank) read(count int, tuning tuning) {
	if t.size == 0 {
		t.size, t.depth = tuning.size, tuning.depth
		for c := range t.at {
			t.at[c] = t.lengths[c] * tuning.size
		}
	}
	const fastest = 0.3 * slab / (0.3 * Rate) // so that a turned size bends the pitch by little
	t.size += min(max(0.02*(tuning.size-t.size), -fastest), fastest)
	tuning.depth = t.depth + min(max(tuning.depth-t.depth, -1), 1)
	t.tuning = tuning
	// ten turns, after which every line is where it began
	t.sweep = 10 * cycle(t.sweep/10, tuning.rate*float32(count)/Rate/10)
	for c, ring := range t.lines {
		move := 1 + signal.Sine(t.sweep*(1+0.1*float32(c))+0.4*float32(c))
		to := max(t.lengths[c]*t.size, 2*slab) + tuning.depth*move
		ring.Read(t.outputs[c][:count], t.at[c]-float32(count), to-float32(count))
		t.at[c] = to
	}
	level := 0.9 * evened(pass(0.5*(t.lengths[0]+t.lengths[3])*t.size, tuning.decay))
	level = risen(t.level, level, count)
	if t.level == 0 {
		t.level = level
	}
	t.network.Level, t.network.Louder = t.level, (level-t.level)/float32(count)
	t.level = level
}

// pass is the gain with which a sound that comes round every so many frames
// falls by 60 dB in a time.
func pass(frames, seconds float32) float32 { return signal.Exp2(-9.965784 * frames / (seconds * Rate)) }

// again is the gain of repeats every so many frames, for a knob from 0 to 1:
// at its end they fall by 60 dB in some seconds.
func again(knob, frames, seconds float32) float32 {
	return knob * (1.8 - 0.8*knob) * pass(frames, seconds)
}

// evened keeps most of what piles up in a loop away from its level: a long
// tail is a little louder than a short one.
func evened(gain float32) float32 { return signal.Exp2(0.35 * signal.Log2(1-gain*gain)) }

// risen lets the level of a loop rise to a new one in about half a second, or a
// long tail would burst out as its decay is turned down.
func risen(from, to float32, count int) float32 {
	if from == 0 || to < from {
		return to
	}
	return from + min(float32(count)/(0.4*Rate), 1)*(to-from)
}

// smoothing is the gain of a low pass y += pole (x - y).
func smoothing(frequency float32) float32 { return 1 - signal.Exp2(-9.064720*frequency/Rate) }

// write mixes the lines, damps them and puts them back with left and right, and
// then puts what came out of the tank in left and right.
func (t *tank) write(left, right []float32) {
	const scale = 0.35355339 // 1/√8, by which the matrix is too loud
	network := &t.network
	network.Damp, network.Split = smoothing(t.damp), smoothing(400)
	for c := range t.lines {
		gain, lows := pass(t.at[c], t.decay), pass(t.at[c]+float32(t.smear[c]), t.decay*t.bass)
		network.Gain[c], network.Lows[c] = scale*gain, scale*(lows/pass(float32(t.smear[c]), t.decay)-gain)
	}
	network.Mix(&t.outputs, left, right)
	for c, line := range t.lines {
		values := t.outputs[c][:len(left)]
		t.smears[c].Allpass(values, t.smear[c], t.blur, pass(float32(t.smear[c]), t.decay))
		line.Write(values)
	}
}

// play sends left and right through the tank.
func (t *tank) play(left, right []float32, tuning tuning) {
	t.read(len(left), tuning)
	t.write(left, right)
}

// diffuser smears each sound into many echoes, apart on each side.
type diffuser struct {
	rings  [2][6]*signal.Ring
	frames [2][6]int
	gain   float32       // on its way to where it should be
	gains  [2][6]float32 // of each ring just now
}

// newDiffuser makes one whose echoes are up to so many milliseconds apart.
func newDiffuser(longest float32) *diffuser {
	diffuser := &diffuser{}
	for side := range diffuser.rings {
		for i, milliseconds := range scatter(6, max(longest/12, 0.8), longest, uint32(3+side)) {
			diffuser.frames[side][i] = int(milliseconds * Rate / 1000)
			diffuser.rings[side][i] = signal.NewRing(diffuser.frames[side][i])
		}
	}
	return diffuser
}

// play smears left and right. No echo of its own lasts longer than a decay in
// seconds, or it would ring on alone behind a short tail.
func (d *diffuser) play(left, right []float32, gain, decay float32) {
	if d.gain == 0 {
		d.gain = gain
	}
	if d.gain += 0.06 * (gain - d.gain); max(d.gain-gain, gain-d.gain) < 1e-4 {
		d.gain = gain
	}
	for side, samples := range [2][]float32{left, right} {
		for i, ring := range d.rings[side] {
			frames := d.frames[side][i]
			from, to := d.gains[side][i], min(d.gain, pass(float32(frames), decay))
			if from == to || from == 0 {
				ring.Allpass(samples, frames, to, 1)
			} else {
				ring.Turn(samples, frames, from, to, 1)
			}
			d.gains[side][i] = to
		}
	}
}

// crowd is a wall of single echoes over a time, each side with its own: too
// many to count and in no order, like the "velvet noise" of Karjalainen and
// Järveläinen (AES 30th Conference, 2007). How loud each is makes the shape
// of the sound: a swell, a wall, the corners of a room.
type crowd struct {
	in   [2]*signal.Ring
	at   [2][]float32 // parts of the time
	sign [2][]float32
	from int // frames of the time, before and after it changed
	to   int
	fade float32
}

func newCrowd(count int, seconds float32) *crowd {
	crowd := &crowd{}
	for side := range crowd.in {
		crowd.in[side] = signal.NewRing(int(seconds * Rate))
		crowd.at[side] = make([]float32, count)
		crowd.sign[side] = make([]float32, count)
		for i, v := range scatter(count, 1, 2, uint32(21+side)) {
			crowd.at[side][i] = octaves(v)
			crowd.sign[side][i] = float32(1 - 2*((i*7+side*3)>>1&1))
		}
	}
	return crowd
}

// turn follows a time in frames: the echoes jump to a new one by a crossfade.
func (e *crowd) turn(frames float32) {
	if e.fade == 0 {
		if e.to = int(frames); e.from == 0 {
			e.from = e.to
		}
	}
	if e.from != e.to {
		if e.fade += slab / (0.1 * Rate); e.fade >= 1 {
			e.from, e.fade = e.to, 0
		}
	}
}

// write takes left and right in, and with them a part of what went in a time ago.
func (e *crowd) write(left, right []float32, again float32) {
	next := curve(e.fade)
	for side, samples := range [2][]float32{left, right} {
		if again > 0 {
			e.in[side].Tap(samples, e.from-len(samples), again*(1-next))
			e.in[side].Tap(samples, e.to-len(samples), again*next)
		}
		e.in[side].Write(samples)
	}
}

// play turns left and right into the echoes, each as loud as the shape has it at its
// part of the time, from 0 to 1.
func (e *crowd) play(left, right []float32, shape func(at float32) float32) {
	clear(left)
	clear(right)
	e.add(left, right, 0, 1, shape)
}

// add adds the echoes from one part of the time to another to left and right.
func (e *crowd) add(left, right []float32, from, to float32, shape func(at float32) float32) {
	next := curve(e.fade)
	for side, out := range [2][]float32{left, right} {
		for i, at := range e.at[side] {
			if at < from || at >= to {
				continue
			}
			gain := e.sign[side][i] * shape(at)
			e.in[side].Tap(out, int(at*float32(e.from)), (1-next)*gain)
			if next > 0 {
				e.in[side].Tap(out, int(at*float32(e.to)), next*gain)
			}
		}
	}
}

// cycle moves a phase from 0 to 1 on by a part of a turn.
func cycle(phase, by float32) float32 {
	if phase += by; phase >= 1 {
		phase -= float32(int(phase))
	}
	return phase
}

// ramp turns left and right from one level to another.
func ramp(left, right []float32, from, to float32) {
	by := (to - from) / float32(len(left))
	for i := range left {
		g := from + by*float32(i)
		left[i] *= g
		right[i] *= g
	}
}

// rising is the shape of echoes that rise by so many dB.
func rising(decibels float32) func(at float32) float32 {
	return func(at float32) float32 { return signal.Exp2(decibels * (at - 1) / 6.0206) }
}
