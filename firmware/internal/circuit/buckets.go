// Package circuit has the parts of analog devices, in volts.
package circuit

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// Chip is a bucket brigade as its maker's data sheet draws it.
type Chip struct {
	Stages        int
	Gain          float32
	Second, Third float32 // of the curve, against the square and the cube of the volts
	Window        float32 // volts to each side that fit in a bucket
	Left          float32 // of a charge, by all its transfers together
}

// The chips of 1024 and 4096 stages at 15 volts, and of 1024 at 5 volts.
var (
	Buckets1024 = Chip{Stages: 1024, Gain: 1.047, Second: 0.005, Third: 0.0072, Window: 2.5, Left: 0.1}
	Buckets4096 = Chip{Stages: 4096, Gain: 1.122, Second: 0.005, Third: 0.003, Window: 2.45, Left: 0.13}
	Buckets5V   = Chip{Stages: 1024, Gain: 1.26, Second: 0.02, Third: 0.06, Window: 0.7, Left: 0.13}
)

// Buckets is a chip with its clock, without the filters round it. A loop may play a block
// before it records it, as signal.Track says.
type Buckets struct {
	chip  Chip
	track *signal.Track
	head  signal.Head
	twice signal.Twice
	last  float32
	was   float32 // the area under the curve at the last frame
	apart [2 * 64]float32
}

// NewBuckets makes a chip whose clock is never slower than so many hertz. It stands at another now.
func NewBuckets(chip Chip, slowest, clock float32) *Buckets {
	length := float32(chip.Stages) / 2
	return &Buckets{
		chip:  chip,
		track: signal.NewClocked(length/slowest, clock),
		head:  signal.Head{Distance: length, Holds: true, Left: chip.Left},
	}
}

// Play begins a block with the clock of each frame in hertz and leaves what comes out.
func (b *Buckets) Play(out, clock []float32) {
	b.track.Roll(clock)
	b.head.Play(b.track, out)
}

// Record bends the block as the buckets do and puts it in. What the curve takes away is its
// mean on the way from frame to frame, which folds less back.
func (b *Buckets) Record(samples []float32) {
	for part := samples; len(part) > 0; {
		block := part[:min(len(part), len(b.apart)/2)]
		part = part[len(block):]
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
	b.track.Write(samples, 3) // which is what Twice takes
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

// Compress halves the decibels. The gain follows what comes out.
func (c *Compander) Compress(samples []float32) {
	for i, v := range samples {
		v = max(-c.Rail, min(v*c.Unity/c.level, c.Rail))
		c.level += c.pace * (max(v, -v) + rest*c.Unity - c.level)
		samples[i] = v
	}
}

// Expand doubles them. The gain follows what goes in.
func (c *Compander) Expand(samples []float32) {
	for i, v := range samples {
		c.level += c.pace * (max(v, -v) + rest*c.Unity - c.level)
		samples[i] = max(-c.Rail, min(v*c.level/c.Unity, c.Rail))
	}
}
