package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// A cabinet is how loud its box plays each frequency close to the cone, and what a
// place in front of the cone makes of that. The broad curves of the boxes and of the
// microphones are drawn, not measured, and lie further apart than those of many real
// ones. The fine structure of the boxes is that of impulse responses
// by jesterdyne, tc630, tosha73 and Sadiquecat (freesound.org, CC BY 4.0 and CC0),
// Jester Dyne Productions (CC0) and Adventure Kid (adventurekid.se, CC BY 4.0). The place is
// calculated, and the calculation was fitted to those by jesterdyne at the centre and
// at the rim, and to Drossos and others, "Close Miking Empirical Practice
// Verification" (zenodo.org/records/580778, CC BY 4.0), at 3 cm to 1 m.

// graph is how loud something is in half dB, from 40 Hz up, 12 to the octave.
type graph [103]int8

// speakerBox is a cabinet with its speakers.
type speakerBox struct {
	radius float32 // of a cone, in cm
	next   float32 // cm to the next speaker, or 0
	open   float32 // how much of the back is
	graph
}

// capsule is a microphone. The boxes are heard by the first of them.
type capsule struct {
	round float32 // 1 hears from all around, 0.5 from the front, 0 from the front and the back
	beam  float32 // how much of the highs it hears from the front only
	graph
}

const (
	speed     = 34300 // cm that sound goes in a second
	contrast  = 1.95  // how much more a place matters than in front of a real speaker
	rings     = 10    // of the cone, which each have
	corners   = 8     // points on each half
	points    = rings * corners
	coneBins  = 131 // up to 6 kHz, every other of signal.Bins: above, a place matters as much as there
	binWidth  = Rate / 2 / float32(signal.Bins-1)
	coneWidth = 2 * binWidth
)

// microphoneSpot is where the sound is caught: a box, a microphone and its place.
type microphoneSpot struct {
	box, capsule              int
	position, distance, angle float32 // from 0 to 1, in cm, and in degrees
}

// microphoneResponse is all that a spot does to the sound: how loud each frequency
// is, in octaves, and its angle.
type microphoneResponse struct {
	microphoneSpot
	pressure [2][coneBins]complex64 // of the air, and its slope from close by
	octaves  [signal.Bins]float32
	phases   [signal.Bins]float32
	power    float32 // of a guitar, after it
}

// ripple is a sound that comes from one place, as it is at one frequency after another.
type ripple struct{ now, step complex64 }

// newRipple makes a wave that comes after so many seconds and loses some of
// each kHz, for bins of a width.
func newRipple(level, seconds, loss, width float32) ripple {
	sine, cosine := math.Sincos(-2 * math.Pi * float64(width*seconds))
	size := math.Exp(float64(-loss * width / 1000))
	return ripple{complex(level, 0), complex(float32(size*cosine), float32(size*sine))}
}

// radiate adds what comes from one point of the cone. The voice coil pushes the
// cone at its cap. From there a wave runs out to the rim, dies on its way the sooner
// the higher it is, and comes back: so the highs come from the centre. The
// microphone hears each point over another way, its lows swell close to a point,
// and what comes from its side is dull.
func (r *microphoneResponse) radiate(point int) {
	if point == 0 {
		clear(r.pressure[0][:])
		clear(r.pressure[1][:])
	}
	radius, capsule := boxes[r.box].radius, &capsules[r.capsule]
	tilt, around := math.Sincos(float64(r.angle) * math.Pi / 180)
	turned, straight := float32(tilt), float32(around)
	dome := 0.22 * radius
	ring := (float32(point/corners) + 0.5) / rings * radius
	sine, cosine := math.Sincos((float64(point%corners) + 0.5) / corners * math.Pi)
	out, depth := max(ring-dome, 0), -0.45*radius
	if out > 0 {
		depth *= 1 - out/(radius-dome)
	} else {
		depth += 0.18 * radius * (1 - ring*ring/(dome*dome))
	}
	// turning takes the front of the microphone towards the rim
	x := ring*float32(cosine) - radius*signal.Exp2(0.75*signal.Log2(r.position+1e-6)) - 3*turned
	y, z := ring*float32(sine), depth-r.distance-1.5
	way := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	front := (x*turned - z*straight) / way
	level := ring / (radius * rings * corners / 2) / way
	slope := level * (1 - capsule.round) * front
	aside, dull, rim := capsule.beam*(1-front), radius/13, 2*(radius-dome)-out
	first := newRipple(1, way/speed+out/120000, 1.1*dull*out/(radius-dome)+aside, coneWidth)
	second := newRipple(-0.8, way/speed+rim/60000, 0.66*dull*rim/(radius-dome)+aside, coneWidth)
	level = level*capsule.round + slope
	slope *= speed / (2 * math.Pi * coneWidth) / way
	for bin := range coneBins {
		sum := first.now + second.now
		r.pressure[0][bin] += complex(level*real(sum), level*imag(sum))
		r.pressure[1][bin] += complex(slope*real(sum), slope*imag(sum))
		first.now *= first.step
		second.now *= second.step
	}
}

// add adds, over a quarter of the bins, what the box and the microphone are, and what
// comes from the next speaker, from the floor and out of an open back.
func (r *microphoneResponse) add(quarter int) {
	box, capsule := &boxes[r.box], &capsules[r.capsule]
	from := quarter * (signal.Bins - 1) / 4
	if quarter == 0 {
		r.power = 0
	}
	to := from + (signal.Bins-1)/4
	if quarter == 3 {
		to++
	}
	near := r.distance + 4
	var others [3]ripple
	for i, path := range [3]struct{ way, level, loss float32 }{{box.next, 0.7, 0.1}, {90, 0.75, 0.1}, {0, -box.open, 2}} {
		far := float32(math.Hypot(float64(near), float64(path.way)))
		if path.level < 0 {
			far = near + 45
		}
		if path.way == 0 && path.level >= 0 {
			continue
		}
		seconds, level := (far-near)/speed, path.level*near/far
		start := newRipple(level, seconds, path.loss, binWidth*float32(from))
		others[i] = newRipple(1, seconds, path.loss, binWidth)
		others[i].now = start.now * start.step
	}
	for bin := from; bin < to; bin++ {
		more := 1 + others[0].now + others[1].now + others[2].now
		for i := range others {
			others[i].now *= others[i].step
		}
		half := min(max(bin/2, 1), coneBins-2)
		part := min(max(0.5*float32(bin)-float32(half), 0), 1)
		cone := r.loud(half) + part*(r.loud(half+1)-r.loud(half))
		r.octaves[bin] = contrast*cone + 0.5*signal.Log2(powerOf(more)+1e-6) + (box.at(bin)+capsule.at(bin))*(0.5/6.0206)
		r.power += guitarPower[bin] * signal.Exp2(2*r.octaves[bin])
	}
}

// at is what a bin is after the microphone, as loud as a guitar before it, some
// frames late.
func (r *microphoneResponse) at(bin int, late float32) complex64 {
	size := signal.Exp2(r.octaves[bin]) / float32(math.Sqrt(float64(r.power)))
	angle := r.phases[bin] - late*float32(bin)*(math.Pi/float32(signal.Bins-1))
	return complex(size*signal.Sin(angle+math.Pi/2), size*signal.Sin(angle))
}

// guitarPower is how much of the sound of a guitar is at each bin.
var guitarPower = func() (all [signal.Bins]float32) {
	var sum float32
	for bin := range all {
		if frequency := float32(bin) * binWidth; frequency > 75 {
			all[bin] = signal.Exp2(-0.8*signal.Log2(frequency)) / (1 + frequency*frequency/(1300*1300))
			sum += all[bin]
		}
	}
	for bin := range all {
		all[bin] /= sum
	}
	return all
}()

// loud is how loud the cone is at a bin, in octaves.
func (r *microphoneResponse) loud(bin int) float32 {
	turned := r.pressure[1][bin]
	turned = complex(imag(turned), -real(turned)) // over i
	return 0.5 * signal.Log2(powerOf(r.pressure[0][bin]+turned*complex(1/float32(bin), 0))+1e-12)
}

func powerOf(v complex64) float32 { return real(v)*real(v) + imag(v)*imag(v) }

// places are where the bins are in a graph.
var places = func() (all [signal.Bins]float32) {
	for bin := range all {
		all[bin] = 12 * signal.Log2(max(float32(bin), 0.5)*binWidth/40)
	}
	return all
}()

// at is how loud a graph is at a bin. Below its first entry it falls by 24 dB an octave.
func (t *graph) at(bin int) float32 {
	place := places[bin]
	if place < 0 {
		return float32(t[0]) + 4*place
	}
	low := min(int(place), len(t)-2)
	part := min(place-float32(low), 1)
	return float32(t[low]) + part*float32(t[low+1]-t[low])
}

// The boxes, each as an even microphone in its reference place hears it. Saved sounds know them by their number.
var boxes = [...]speakerBox{
	{8.5, 0, 0, graph{-127, -127, -121, -116, -112, -107, -103, -98, -94, -89, -84, -79, -74, -68, -63, -57, -53, -49, -44, -40, -36, -32, -28, -25, -22, -19, -15, -12, -8, -5, -4, -2, 0, 3, 4, 6, 8, 10, 11, 12, 12, 12, 12, 12, 11, 11, 11, 10, 9, 8, 6, 4, 3, 8, 7, 6, 4, 4, 3, 2, 2, 2, 1, 2, 3, 3, 7, 5, 2, -4, -3, 3, 7, 14, 20, 26, 28, 31, 33, 31, 33, 38, 45, 43, 35, 24, 33, 41, 37, 25, 15, 21, 18, 21, 10, 6, 2, -2, -7, -11, -15, -19, -23}},            // 1x8
	{13, 0, 0.6, graph{-88, -83, -79, -74, -70, -66, -62, -58, -53, -48, -42, -36, -29, -23, -17, -11, -6, -2, 1, 5, 9, 12, 16, 17, 17, 17, 18, 18, 16, 14, 16, 15, 11, 7, 7, 6, 1, -5, -4, -7, -9, -6, -11, -9, -9, -13, -7, -13, -16, -21, -6, -9, -10, -9, -9, -17, -10, -8, -9, -1, -1, -5, -2, 1, 3, 0, 6, 8, 24, 34, 38, 40, 44, 42, 42, 46, 49, 52, 49, 43, 46, 48, 46, 37, 40, 45, 47, 44, 39, 42, 46, 51, 57, 57, 54, 52, 50, 47, 43, 38, 34, 30, 26}},        // 1x12 open
	{13, 32, 0, graph{-82, -76, -70, -64, -59, -54, -49, -44, -40, -35, -30, -25, -20, -15, -10, -6, -6, -3, 0, -1, 4, 10, 9, 10, 13, 19, 16, 20, 17, 15, 14, 13, 12, 10, 9, 10, 8, 5, 6, 4, 1, -1, -1, -3, -3, -4, -5, -7, -9, -11, -13, -20, -15, -16, -23, -20, -19, -21, -19, -19, -18, -22, -23, -24, -19, -14, -12, -9, -5, -2, 3, 8, 12, 15, 18, 18, 25, 32, 30, 30, 31, 30, 34, 34, 36, 38, 39, 37, 23, 11, 17, 20, 18, 15, 11, 8, 6, 3, 0, -3, -7, -11, -15}}, // 2x12 closed
	{13, 30, 0, graph{-71, -65, -58, -51, -46, -41, -36, -31, -26, -21, -15, -10, -4, 1, 6, 8, 10, 11, 11, 11, 13, 15, 16, 15, 14, 14, 16, 16, 13, 10, 9, 10, 7, 6, 3, 2, -2, -3, -4, -7, -9, -7, -6, -8, -8, -13, -13, -15, -11, -12, -7, -8, -9, -6, -9, -10, -13, -9, 3, 7, 8, 7, 6, 9, 15, 24, 25, 28, 35, 42, 49, 56, 54, 56, 60, 58, 60, 67, 77, 78, 79, 85, 89, 87, 88, 94, 90, 82, 79, 69, 55, 38, 33, 33, 37, 34, 31, 28, 27, 26, 22, 18, 14}},                // 4x12 bright
	{16.5, 0, 0, graph{-44, -38, -32, -26, -22, -19, -15, -13, -10, -8, -5, -1, 0, 2, 4, 6, 7, 8, 8, 8, 9, 9, 9, 8, 8, 8, 8, 8, 6, 6, 6, 5, 6, 5, 2, 1, -1, -4, -4, -4, -4, -5, -7, -8, -8, -6, -6, -7, -6, -6, -5, -4, -5, -4, -2, -3, -3, -3, -1, 1, 4, 8, 13, 16, 21, 21, 28, 25, 17, 26, 21, 22, 27, 21, 12, 20, 14, 15, 18, 9, 2, 5, 6, 3, 7, 16, 11, 8, 15, -2, 3, 0, -3, -6, -9, -11, -14, -17, -20, -23, -27, -31, -35}},                                       // 1x15 bass
	{10.5, 26, 0, graph{-46, -39, -32, -26, -21, -17, -13, -9, -6, -3, -1, 2, 5, 7, 10, 12, 13, 14, 14, 17, 19, 19, 16, 17, 16, 14, 13, 10, 6, 2, 0, -2, -3, -4, -5, -5, -6, -7, -6, -10, -9, -7, -8, -8, -8, -9, -5, -7, -7, -8, -5, -17, -3, 4, 5, 2, 2, 1, -2, 2, -1, -4, 2, -2, -7, -9, -7, -3, -5, -4, 0, 6, 10, 20, 29, 41, 41, 37, 50, 55, 57, 49, 44, 44, 35, 37, 38, 25, 18, 18, 18, 15, 8, -3, -11, -7, -11, -10, -13, -17, -21, -25, -29}},                  // 8x10 bass
	{10.5, 0, 0.5, graph{-107, -102, -96, -90, -85, -81, -77, -72, -68, -63, -59, -54, -49, -44, -39, -35, -32, -29, -25, -22, -19, -16, -13, -11, -9, -6, -3, -2, -1, 1, 2, 3, 4, 4, 5, 5, 5, 5, 4, 4, 4, 3, 3, 2, 2, 1, 0, -1, -2, -3, 3, 4, 3, 2, 3, 3, 3, 3, 3, 2, 2, 3, 1, 3, 2, -4, -10, -16, -11, -11, -6, -3, 1, 4, 8, 13, 15, 24, 35, 52, 57, 53, 48, 55, 71, 71, 61, 51, 53, 51, 54, 42, 38, 34, 30, 25, 21, 17, 12, 8, 4, 0, -4}},                           // 1x10
	{13, 0, 0, graph{-89, -83, -77, -71, -67, -63, -58, -54, -50, -46, -42, -39, -35, -31, -27, -22, -19, -16, -14, -12, -10, -8, -6, -1, 3, 8, 10, 10, 11, 11, 13, 13, 12, 10, 10, 10, 10, 9, 7, 6, 6, 6, 4, 3, -2, -5, -7, -7, -9, -10, -13, -14, -6, -6, -10, -14, -12, -12, -10, -9, -8, -7, -3, 1, 1, 1, 7, 10, 13, 18, 19, 25, 24, 23, 27, 26, 26, 24, 26, 28, 35, 33, 24, 27, 29, 28, 29, 27, 22, 24, 23, 16, 10, 10, 10, 8, 5, 2, -1, -4, -8, -12, -16}},       // 1x12 closed
	{13, 34, 0.6, graph{-82, -77, -72, -68, -64, -61, -57, -53, -49, -45, -41, -36, -32, -27, -23, -16, -14, -12, -11, -10, -9, -8, -8, -8, -7, -4, 0, 1, -1, -1, -1, -2, -3, -4, -4, -5, -4, -4, -4, -3, -3, -2, -1, 0, 2, 4, 6, 6, 5, 3, 4, 6, 5, 4, 5, 7, 6, 6, 7, 9, 9, 8, 11, 13, 13, 12, 11, 18, 23, 30, 37, 42, 51, 56, 54, 46, 55, 55, 72, 79, 82, 86, 91, 93, 99, 100, 95, 87, 75, 71, 75, 77, 82, 80, 67, 64, 61, 58, 55, 52, 48, 44, 40}},                   // 2x12 open
	{13, 32, 0.5, graph{-87, -82, -76, -70, -66, -61, -57, -53, -48, -44, -39, -35, -30, -26, -21, -17, -13, -11, -9, -6, -3, 0, 3, 4, 5, 7, 7, 7, 8, 9, 8, 7, 8, 10, 9, 8, 8, 8, 8, 6, 6, 3, -3, -3, -5, -7, -16, -16, -5, -2, -7, -12, -7, -7, -10, -15, -9, -8, -9, 4, 7, 6, 8, 16, 22, 24, 23, 33, 38, 49, 50, 55, 60, 60, 58, 68, 71, 70, 68, 67, 62, 61, 64, 62, 60, 62, 61, 46, 39, 48, 42, 43, 42, 34, 38, 36, 33, 31, 29, 26, 22, 18, 14}},                    // 2x12 alnico
	{10.5, 28, 0.5, graph{-89, -83, -78, -72, -68, -63, -59, -54, -49, -44, -38, -32, -26, -20, -15, -10, -7, -5, -3, 2, 5, 5, 7, 9, 10, 11, 11, 10, 9, 9, 8, 7, 4, 6, 4, 1, -5, -5, -4, -7, -10, -8, -8, -11, -6, -12, -9, -9, -11, -5, -7, -8, -11, 5, 6, 4, 5, 5, -6, 1, 3, 2, 7, 8, 3, 3, 6, 6, -1, 2, 1, 11, 20, 21, 24, 30, 31, 34, 48, 56, 68, 74, 79, 85, 92, 91, 82, 80, 79, 76, 66, 55, 51, 47, 43, 43, 40, 33, 29, 25, 21, 17, 13}},                         // 2x10 open
	{10.5, 28, 0.5, graph{-73, -67, -61, -55, -51, -46, -42, -38, -35, -31, -27, -23, -19, -15, -11, -9, -7, -6, -4, -3, -3, -2, 0, 1, 2, 2, 1, -1, -3, -6, -8, -9, -9, -8, -9, -9, -9, -9, -9, -7, -8, -8, -6, -4, -1, 2, 6, 9, 9, 8, 7, 8, 10, 9, 9, 10, 10, 9, 9, 5, 2, 0, -4, -7, -10, -10, -11, -12, -11, -8, -7, -3, -3, 7, 12, 11, 28, 31, 41, 55, 56, 53, 64, 60, 62, 63, 51, 40, 37, 32, 25, 24, 29, 21, 13, 20, 2, 8, 5, 3, -1, -5, -9}},                     // 4x10 open
	{13, 30, 0, graph{-47, -38, -30, -22, -16, -10, -5, -1, 3, 7, 10, 14, 17, 20, 23, 27, 29, 30, 30, 29, 30, 29, 28, 27, 25, 23, 21, 18, 15, 11, 7, 6, 5, 3, 0, -1, -5, -5, -7, -9, -10, -11, -11, -10, -12, -15, -12, -18, -22, -19, -10, -13, -12, -14, -10, -11, -6, -5, -5, 5, 6, 5, 5, 8, 14, 24, 28, 33, 40, 48, 54, 60, 56, 56, 60, 58, 69, 75, 79, 82, 89, 94, 100, 100, 102, 109, 104, 90, 88, 73, 74, 60, 55, 52, 52, 48, 44, 40, 37, 34, 30, 26, 22}},      // 4x12 scooped
	{13, 30, 0, graph{-87, -81, -74, -68, -63, -59, -54, -49, -44, -39, -33, -28, -22, -17, -12, -7, -6, -4, -2, 0, 2, 2, 2, 3, 3, 4, 3, 2, 1, 0, -1, 0, 1, 0, 0, 1, 0, -2, -2, -2, -3, -3, -2, -2, -2, -2, -3, -5, 0, -1, 0, 2, -2, 0, -2, -6, 2, 0, 1, 8, 10, 7, 13, 11, 14, 16, 14, 16, 21, 25, 26, 30, 30, 27, 22, 21, 30, 30, 30, 26, 24, 23, 24, 23, 20, 20, 19, 5, 12, 16, 8, 9, 13, 11, 5, 3, 1, -1, -3, -6, -10, -14, -18}},                                   // 4x12 vintage
	{10.5, 27, 0, graph{-47, -39, -31, -24, -19, -14, -10, -7, -5, -3, -1, 1, 3, 5, 7, 9, 10, 11, 10, 12, 14, 12, 9, 8, 8, 6, 5, 4, 1, 0, -1, -1, -1, -1, 0, 1, 1, 2, 3, 0, 1, 3, 2, 0, -1, -3, 0, -4, -4, -6, -5, -19, -6, 0, -1, -4, -4, -5, -7, -2, -3, -5, 2, -1, -4, -6, -1, 5, 5, 8, 13, 20, 25, 31, 31, 38, 39, 37, 53, 60, 65, 65, 72, 84, 84, 94, 102, 95, 93, 97, 99, 98, 94, 86, 79, 86, 84, 87, 85, 82, 78, 74, 70}},                                       // 2x10 tweeter
	{10.5, 27, 0, graph{-52, -46, -39, -33, -29, -24, -20, -17, -13, -10, -7, -4, -1, 2, 5, 8, 9, 10, 10, 14, 16, 17, 16, 17, 18, 18, 18, 17, 16, 16, 16, 16, 15, 13, 12, 13, 12, 10, 10, 5, 4, 3, -2, -6, -10, -13, -14, -17, -19, -17, -21, -25, -28, -16, -18, -19, -22, -19, -19, -12, -9, -9, 0, 2, -1, -2, -5, 1, 9, 10, 15, 19, 25, 33, 41, 42, 42, 49, 49, 60, 65, 66, 63, 66, 67, 72, 68, 69, 75, 75, 68, 72, 60, 65, 59, 46, 50, 55, 52, 49, 45, 41, 37}},    // 4x10 horn
	{16.5, 42, 0, graph{-33, -28, -23, -18, -14, -11, -8, -4, -1, 2, 5, 9, 10, 13, 16, 15, 17, 22, 20, 19, 22, 29, 27, 30, 28, 26, 24, 21, 18, 14, 10, 8, 6, 1, -2, -6, -12, -16, -18, -21, -20, -21, -19, -20, -20, -20, -20, -24, -19, -14, -19, -12, -5, -6, 4, 6, 10, 9, 10, 10, 16, 23, 25, 28, 33, 34, 37, 41, 42, 43, 43, 41, 41, 42, 30, 20, 16, 13, 18, 20, 22, 24, 26, 27, 17, 6, 14, 20, 18, 16, 11, 8, 5, 3, 0, -3, -6, -9, -12, -15, -19, -23, -27}},      // 2x15 bass
	{20, 0, 0, graph{-8, -4, 0, 3, 6, 8, 10, 13, 13, 14, 14, 15, 17, 18, 19, 20, 19, 19, 18, 17, 16, 15, 14, 13, 11, 10, 9, 7, 7, 7, 5, 3, 1, -1, -3, -2, -2, -4, -5, -7, -8, -6, -5, -6, -5, -5, -4, -3, -3, -5, -3, -5, -6, -7, -7, -6, -5, -3, 0, 2, 6, 6, 10, 13, 3, 11, 13, 11, 17, 20, 14, 22, 24, 23, 26, 26, 12, 16, 16, 17, 14, 25, 31, 19, 31, 22, 20, 23, 20, 17, 14, 11, 8, 5, 2, -2, -5, -8, -12, -16, -20, -24, -28}},                                    // 1x18 bass
}

// The microphones.
var capsules = [...]capsule{
	{0.5, 0.35, graph{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},                                                                                                                               // dynamic
	{0.5, 0.35, graph{8, 8, 9, 9, 9, 9, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 9, 9, 8, 8, 7, 7, 6, 6, 5, 4, 4, 3, 2, 1, 1, 0, -1, -1, -2, -2, -3, -3, -4, -4, -4, -5, -5, -5, -5, -6, -6, -6, -6, -7, -7, -7, -7, -8, -8, -8, -8, -9, -9, -9, -9, -10, -10, -10, -10, -9, -9, -9, -9, -8, -8, -7, -6, -4, -3, -1, 1, 3, 5, 6, 7, 8, 9, 11, 12, 14, 15, 17, 18, 19, 21, 22, 23, 24, 25, 26, 27, 27, 28, 28, 28, 28}},                                                 // condenser
	{0, 0.4, graph{0, 0, 1, 1, 1, 1, 2, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 6, 7, 7, 7, 7, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 7, 7, 6, 6, 5, 5, 4, 4, 3, 3, 2, 2, 1, 1, 0, 0, 0, -1, -1, -1, -1, -2, -2, -2, -2, -3, -3, -3, -3, -4, -4, -4, -5, -5, -6, -6, -7, -7, -8, -8, -9, -10, -11, -13, -14, -15, -17, -18, -20, -22, -23, -25, -26, -28, -29, -31, -32, -33, -35, -36, -38, -40, -42, -43, -45, -47, -48, -48, -48, -48}},                                                // ribbon
	{1, 0.5, graph{18, 18, 18, 18, 18, 18, 18, 18, 18, 17, 17, 16, 16, 15, 15, 14, 14, 13, 11, 10, 9, 8, 6, 5, 4, 3, 1, 0, -1, -2, -4, -5, -6, -6, -6, -6, -6, -6, -6, -6, -6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 10, 11, 11, 11, 11, 12, 12, 12, 11, 11, 10, 10, 9, 9, 8, 7, 6, 4, 3, 1, -2, -5, -8, -10, -11, -12, -13, -14, -13, -13, -12, -12, -13, -13, -14, -14, -16, -17, -19, -20, -22, -23, -24, -24, -24, -24}},                              // broadcast
	{0.5, 0.35, graph{28, 28, 28, 28, 28, 28, 28, 28, 28, 27, 26, 25, 24, 23, 22, 21, 20, 18, 17, 15, 14, 12, 11, 9, 8, 6, 5, 3, 2, 0, -1, -3, -4, -6, -7, -8, -9, -10, -12, -13, -14, -15, -15, -16, -16, -17, -17, -18, -18, -18, -17, -17, -17, -17, -16, -16, -16, -15, -14, -13, -12, -11, -10, -9, -8, -7, -6, -5, -4, -3, -2, -1, 1, 3, 5, 7, 9, 10, 11, 13, 14, 12, 10, 9, 7, 3, 0, -4, -7, -9, -11, -13, -14, -16, -17, -19, -20, -22, -23, -24, -24, -24, -24}}, // kick drum
}
