package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "looper", Title: "Looper", Group: "utility",
		About: "Records, plays and layers up to a minute",
		New:   newLooper, Parameters: []Parameter{
			switchKnob("loop", "Loop", 0, "stop", "record", "play", "overdub", "clear"),
			{Name: "level", Title: "Level", Unit: "dB", Min: -40, Max: 6},
			percentKnob("feedback", "Overdub feedback", 0, 100),
			switchKnob("speed", "Speed", 0, "normal", "half"),
			switchKnob("direction", "Direction", 0, "forward", "reverse"),
			switchKnob("quantize", "Quantize", 0, "off", "beat", "bar"),
		}})
}

const (
	loopStop = iota
	loopRecord
	loopPlay
	loopOverdub
	loopClear
)

const longestLoop = 60 * Rate

// looper records what is played, up to a minute of it, and plays it round and
// round. Record starts a new loop; play or overdub ends it, at once or on the
// nearest beat or bar, and goes on. Overdub with no loop starts one too. Stop
// goes back to the start.
type looper struct {
	tape      []float32
	want      int // the switch
	started   bool
	recording bool
	ready     bool // there is a loop
	written   int  // frames recorded
	end       int  // where the recording ends, or 0 while nobody knows
	length    int  // of the loop

	cell      int     // the head is at this frame of the loop
	part      float32 // and this far on to the next
	speed     float32
	passed    bool    // it has just passed a frame,
	hit       int     // so an overdub goes here,
	late      float32 // so long before now, from 0 to 1
	past      float32
	open, dub float32 // how far the loop is heard, and overdubbed
	dull      signal.StateVariable
	level     signal.Smooth
	keep      signal.Smooth
}

func newLooper() Block { return &looper{tape: gentle.Make[float32](longestLoop + fade)} }

func (k *looper) holds(func(int) float32) (map[any]int, int) {
	return map[any]int{k: 4 * len(k.tape)}, 0
}

func (k *looper) Process(samples, knobs []float32, context *Context) {
	want := choice(knobs[0], 5)
	if !k.started {
		// a preset does not press the switch, a foot does
		k.started, k.want = true, want
	}
	if want != k.want {
		k.want = want
		k.press(knobs, context)
	}
	level, keep := signal.Gain(knobs[1]), knobs[2]/100
	speed := float32(1) - 0.5*knobs[3]
	if knobs[4] > 0.5 {
		speed = -speed
	}
	if !k.recording && k.open == 0 && (!k.ready || want == loopStop) {
		k.home(0, speed)
		k.level.Value, k.keep.Value = level, keep
		return
	}
	k.dull.Tune(20000*max(k.speed, -k.speed, 0.05), 0.6)
	for i, in := range samples {
		if k.recording {
			k.record(in, speed)
		}
		open, dub := float32(0), float32(0)
		if k.ready && want != loopStop {
			open = 1
			if want == loopOverdub {
				dub = 1
			}
		}
		k.open, k.dub = towards(k.open, open, 1.0/fade), towards(k.dub, dub, 1.0/fade)
		smooth, _, _ := k.dull.Process(in)
		if k.open > 0 {
			samples[i] = in + k.level.Next(level)*curve(k.open)*k.read()
			// an overdub rests while the head turns round
			g := curve(k.dub) * min(max(4*max(k.speed, -k.speed)-0.5, 0), 1)
			if g > 0 && k.passed && (k.ready || !k.recording) {
				old := k.tape[k.hit]
				k.tape[k.hit] = signal.Bound(old*(1-g*(1-k.keep.Next(keep))) + g*(smooth+k.late*(k.past-smooth)))
			}
			k.speed += 0.0005 * (speed - k.speed)
			if d := speed - k.speed; d < 1e-3 && d > -1e-3 {
				k.speed = speed
			}
			k.move()
		}
		k.past = smooth
	}
}

// press does what the switch says.
func (k *looper) press(knobs []float32, context *Context) {
	switch {
	case k.want == loopClear:
		k.recording, k.ready = false, false
	case k.want == loopRecord || k.want == loopOverdub && !k.ready && !k.recording:
		k.recording, k.ready, k.written, k.end = true, false, 0, 0
	case k.recording && k.end == 0:
		k.end = max(k.written, Rate/10)
		if unit := Seconds([]float32{0, 5, 1}[choice(knobs[5], 3)], context) * Rate; unit > 0 {
			times := max(math.Round(float64(float32(k.written)/unit)), 1)
			k.end = int(min(times, longestLoop/float64(unit)) * float64(unit))
		}
	}
}

// record takes a frame. It goes on for a little after the end of the loop, to
// fade that out over the start, so that the loop has no seam.
func (k *looper) record(in, speed float32) {
	if k.end == 0 && k.written == longestLoop {
		k.end = longestLoop
	}
	if k.end > 0 && k.written >= k.end && !k.ready {
		k.ready, k.length = true, k.end
		k.home(k.written-k.end, speed)
	}
	if k.end == 0 || k.written < k.end+fade {
		k.tape[k.written] = in
		k.written++
	} else if k.open == 0 || k.cell > fade+3 { // not under the head
		k.recording = false
		for i, v := range k.tape[k.end : k.end+fade] {
			k.tape[i] = v + curve(float32(i)/fade)*(k.tape[i]-v)
		}
	}
}

// home sends the head to where the loop starts, or some frames on.
func (k *looper) home(on int, speed float32) {
	k.cell, k.part, k.speed, k.dub = on, 0, speed, 0
	if speed < 0 {
		k.cell = max(k.length-1-on, 0)
	}
	k.passed = false
}

// read returns the loop at the head, between frames by a cubic Hermite curve.
func (k *looper) read() float32 {
	var around [4]float32
	for i := range around {
		cell := k.around(k.cell + i - 1)
		if k.recording && !k.ready {
			// a new loop comes in over this one, which fades out ahead of it
			cell = max(cell, k.written+1)
		}
		around[i] = k.tape[cell]
	}
	c1 := 0.5 * (around[2] - around[0])
	c2 := around[0] - 2.5*around[1] + 2*around[2] - 0.5*around[3]
	c3 := 0.5*(around[3]-around[0]) + 1.5*(around[1]-around[2])
	return ((c3*k.part+c2)*k.part+c1)*k.part + around[1]
}

// move moves the head by its speed, one frame of the loop at most, and notes
// the frame for an overdub to go to: three behind the one that it passes, as it
// still reads those between.
func (k *looper) move() {
	to := k.part + k.speed
	whole := float32(math.Floor(float64(to)))
	mark := whole
	k.passed = k.speed > 0 && whole > 0
	if k.speed < 0 {
		mark = float32(math.Ceil(float64(to)))
		k.passed = mark < k.part
	}
	if k.passed {
		behind := 3
		if k.speed < 0 {
			behind = -3
		}
		k.hit, k.late = k.around(k.cell+int(mark)-behind), (to-mark)/k.speed
	}
	k.cell, k.part = k.around(k.cell+int(whole)), to-whole
}

func (k *looper) around(cell int) int {
	switch {
	case k.recording && !k.ready: // the old loop only fades out
		return min(max(cell, 0), k.length-1)
	case cell < 0:
		return cell + k.length
	case cell >= k.length:
		return cell - k.length
	}
	return cell
}
