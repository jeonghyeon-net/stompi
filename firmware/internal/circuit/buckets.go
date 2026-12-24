package circuit

import (
	"iter"
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Chip is a bucket brigade as its maker's data sheet draws it.
type Chip struct {
	Stages        int
	Gain          float32
	Second, Third float32 // of the curve, against the square and the cube of the volts
	Window        float32 // volts to each side that fit in a bucket
	Left          float32 // of a charge, by all its transfers together
	Noise         float32 // volts, 0 for none
	Slowest       float32 // hertz of a clock below which the chip gets longer instead, or 0
}

// The chips of 1024 and 4096 stages at 15 volts, and of 1024 at 5 volts.
var (
	Buckets1024 = Chip{Stages: 1024, Gain: 1.047, Second: 0.005, Third: 0.0072, Window: 2.5, Left: 0.1}
	Buckets4096 = Chip{Stages: 4096, Gain: 1.122, Second: 0.005, Third: 0.003, Window: 2.45, Left: 0.13}
	Buckets5V   = Chip{Stages: 1024, Gain: 1.26, Second: 0.02, Third: 0.06, Window: 0.7, Left: 0.13}
)

// Buckets is a chip with its clock, without the filters round it. A block begins with Roll, and
// then it is recorded and played in either order, as signal.Track says.
type Buckets struct {
	chip  Chip
	track *signal.Track
	head  signal.Head
	twice signal.Twice
	last  float32
	was   float32 // the area under the curve at the last frame
	apart [2 * 64]float32
	noise noise
}

// NewBuckets makes a chip whose clock is never slower than so many hertz. It stands at another now.
func NewBuckets(chip Chip, slowest, clock float32) *Buckets {
	length := float32(chip.Stages) / 2
	return &Buckets{
		chip:  chip,
		track: signal.NewClocked(length/slowest, clock),
		head:  chip.head(),
	}
}

// Beside makes the same chip with a clock of its own, which hears what this one records.
func (b *Buckets) Beside(clock float32) *Buckets {
	return &Buckets{chip: b.chip, track: b.track.Beside(clock), head: b.chip.head()}
}

func (chip Chip) head() signal.Head {
	return signal.Head{Distance: float32(chip.Stages) / 2, Holds: true, Left: chip.Left, Slowest: chip.Slowest}
}

// Roll begins a block with the clock of each frame in hertz.
func (b *Buckets) Roll(clock []float32) { b.track.Roll(clock) }

// Play leaves what comes out.
func (b *Buckets) Play(out []float32) { b.head.Play(b.track, out) }

// Record bends the block as the buckets do and puts it in. What the curve takes away is its
// mean on the way from frame to frame, which folds less back.
func (b *Buckets) Record(samples []float32) {
	heal(samples)
	b.noise.add(samples, b.chip.Noise)
	for block := range blocks(samples) {
		apart := b.apart[:2*len(block)]
		b.twice.Up(apart, block)
		for i, v := range apart {
			area, way := b.area(v), v-b.last
			bent := float32(0)
			if way*way > 1e-4 {
				bent = (area - b.was) / way
			} else {
				bent = b.bend(v - 0.5*way)
			}
			b.last, b.was = v, area
			apart[i] = b.chip.Gain * (v + bent)
		}
		b.twice.Down(block, apart)
	}
	b.track.Write(samples, late)
}

const late = 3 // frames that signal.Twice takes

// blocks are pieces of a sound that fit where they are kept at twice the rate.
func blocks(samples []float32) iter.Seq[[]float32] { return slices.Chunk(samples, 64) }

// heal puts silence where a sound is no number, or more volts than any device has. What
// remembers would otherwise keep it.
func heal(samples []float32) {
	for i, v := range samples {
		if !(v > -1000 && v < 1000) {
			samples[i] = 0
		}
	}
}

// noise is a hiss that sounds the same each time.
type noise uint32

func (n *noise) add(samples []float32, volts float32) {
	if volts == 0 {
		return
	}
	for i := range samples {
		samples[i] += volts * 1.7320508 * n.next()
	}
}

// next is a number from -1 to 1.
func (n *noise) next() float32 {
	*n = *n*1664525 + 1013904223
	return float32(int32(*n)) * (1.0 / (1 << 31))
}

// bend is how far the curve lies from a straight line, and area is what lies between them.
func (b *Buckets) bend(v float32) float32 {
	u := max(-b.chip.Window, min(v, b.chip.Window))
	return u - v - u*u*(b.chip.Second+u*b.chip.Third)
}

func (b *Buckets) area(v float32) float32 {
	u := max(-b.chip.Window, min(v, b.chip.Window))
	beyond := v - u
	return beyond*(b.bend(u)-0.5*beyond) - u*u*u*(b.chip.Second/3+u*b.chip.Third/4)
}

// Compander is one half of a chip that makes loud and quiet sounds alike before a line, and
// what comes out of the line as different as they were. Its gain follows the mean of a sound
// without its sign, which a capacitor holds.
type Compander struct {
	Unity float32 // the mean, in volts, at which it changes nothing
	Rail  float32 // volts to each side that its amplifier gives
	pace  float32
	level float32
}

// NewCompander makes one whose capacitor takes so many seconds.
func NewCompander(unity, rail, seconds float32) *Compander {
	return &Compander{Unity: unity, Rail: rail, pace: 1 / (seconds * signal.Rate), level: unity * rest}
}

const rest = 7e-4 // of unity: the current that the rectifier takes without a sound

// Compress halves the decibels. The gain follows what comes out, so that both are found at
// once: at the first stroke after silence it falls a thousandfold within a few frames.
func (c *Compander) Compress(samples []float32) {
	heal(samples)
	for i, v := range samples {
		half := 0.5 * c.pace
		level := c.level + half*(rest*c.Unity-c.level)
		level = 0.5 * (level + float32(math.Sqrt(float64(level*level+4*half*c.Unity*max(v, -v)))))
		v = max(-c.Rail, min(v*c.Unity/level, c.Rail))
		c.level += c.pace * (max(v, -v) + rest*c.Unity - c.level)
		samples[i] = v
	}
}

// Expand doubles them. The gain follows what goes in.
func (c *Compander) Expand(samples []float32) {
	heal(samples)
	for i, v := range samples {
		c.level += c.pace * (max(v, -v) + rest*c.Unity - c.level)
		samples[i] = max(-c.Rail, min(v*c.level/c.Unity, c.Rail))
	}
}
