package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// A cabinet is how loud its box plays each frequency close to the cone, and what a place
// in front of the cone makes of that. Each box began as a measured impulse response: by
// jesterdyne, tc630, tosha73 or Sadiquecat (freesound.org, CC BY 4.0 and CC0), Jester
// Dyne Productions (CC0) or Adventure Kid (adventurekid.se, CC BY 4.0). A program then
// moved them apart by 1 to 4 dB, and only within what most of 234 other real ones do.
// What the rim of a cone takes away was measured by jesterdyne between 1 and 5 kHz, and
// is made 2.4 times as strong; the rest of it, and the microphones, are drawn.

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
	speed    = 34300 // cm that sound goes in a second
	boxEdge  = 32    // cm from the middle of a cone to the edge of its box
	octave   = 6.0206
	binWidth = Rate / 2 / float32(signal.Bins-1)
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
	way     float32 // cm to the coil
	octaves [signal.Bins]float32
	phases  [signal.Bins]float32
	loud    guitarLoudness
}

// guitarLoudness is the power of a plain guitar and of one from a loud amp.
type guitarLoudness [2]float32

func (l *guitarLoudness) add(bin int, power float32) {
	l[0] += guitarPower[0][bin] * power
	l[1] += guitarPower[1][bin] * power
}

// size is what it is for both.
func (l *guitarLoudness) size() float32 {
	return float32(math.Sqrt(math.Sqrt(float64(l[0]) * float64(l[1]))))
}

// ripple is a sound that comes from one place, as it is at one frequency after another.
type ripple struct{ now, step complex64 }

// newRipple makes a wave that comes after so many seconds and loses some of
// each kHz, from a bin on.
func newRipple(level, seconds, loss float32, bin int) ripple {
	wave := func(bins float32) complex64 {
		sine, cosine := math.Sincos(-2 * math.Pi * float64(bins*binWidth*seconds))
		size := math.Exp(float64(-loss * bins * binWidth / 1000))
		return complex(float32(size*cosine), float32(size*sine))
	}
	return ripple{complex(level, 0) * wave(float32(bin)), wave(1)}
}

// hear finds, over a quarter of the bins, what comes from the cone, from the next
// speaker, from the floor, from the edge of the box and out of an open back. The highs
// come from the middle of the cone, the more so the bigger it is, and far away its place
// matters less. Close by the lows swell, by a third more dB than they should, unless the
// microphone hears from all around.
func (r *microphoneResponse) hear(quarter int) {
	box, capsule := &boxes[r.box], &capsules[r.capsule]
	from := quarter * (signal.Bins - 1) / 4
	to := from + (signal.Bins-1)/4
	if quarter == 3 {
		to++
	}
	side := box.radius * r.position
	if quarter == 0 {
		r.loud = guitarLoudness{}
		r.way = float32(math.Hypot(float64(side), float64(r.distance+1.5+0.45*box.radius)))
	}
	near := r.distance + 4
	var others [4]ripple
	for i, path := range [4]struct{ way, level, loss float32 }{{box.next - side, 0.7, 0.1}, {90, 0.75, 0.1}, {boxEdge - side, 0.6, 0.1}, {0, -box.open, 2}} {
		far := float32(math.Hypot(float64(near), float64(path.way)))
		if path.level < 0 {
			far = near + 45
		} else if path.way <= 0 {
			continue
		}
		others[i] = newRipple(path.level*near/far, (far-near)/speed, path.loss, from)
	}
	sine, cosine := math.Sincos(float64(r.angle) * math.Pi / 180)
	turned, front := float32(sine), float32(cosine)
	// turning takes the front of the microphone towards the rim
	outside := (r.position + 0.5*turned) / signal.Root(r.distance/40)
	size := 6 * signal.Log2(box.radius/13)
	dull := (10.5*capsule.beam*(1-front) + r.distance/(r.distance+30)) / octave
	heard, pushed := capsule.round+(1-capsule.round)*front, (1-capsule.round)*front*speed/(2*math.Pi*(r.distance+3.5))
	for bin := from; bin < to; bin++ {
		more := 1 + others[0].now + others[1].now + others[2].now + others[3].now
		for i := range others {
			others[i].now *= others[i].step
		}
		frequency := max(float32(bin), 0.5) * binWidth
		swell := pushed / frequency
		place := places[bin]
		r.octaves[bin] = (box.at(place)+capsule.at(place)+outside*rim.at(place+size))*(0.5/octave) -
			dull*min(frequency/1000, 8) + 0.65*signal.Log2(heard*heard+swell*swell) + 0.5*signal.Log2(powerOf(more)+1e-6)
		r.loud.add(bin, signal.Exp2(2*r.octaves[bin]))
	}
}

// at is what a bin is after the microphone, as loud as a guitar before it, some
// frames late.
func (r *microphoneResponse) at(bin int, late float32) complex64 {
	size := signal.Exp2(r.octaves[bin]) / r.loud.size()
	angle := r.phases[bin] - late*float32(bin)*(math.Pi/float32(signal.Bins-1))
	return complex(size*signal.Sin(angle+math.Pi/2), size*signal.Sin(angle))
}

// guitarPower is how much of the sound of a plain guitar, and of a loud amp, is at each bin.
var guitarPower = func() (all [2][signal.Bins]float32) {
	var sums guitarLoudness
	for bin := 1; bin < signal.Bins; bin++ {
		frequency := float32(bin) * binWidth
		if frequency > 75 {
			all[0][bin] = signal.Exp2(-0.8*signal.Log2(frequency)) / (1 + frequency*frequency/(1300*1300))
		}
		low, high := 200/frequency, frequency/3000
		all[1][bin] = signal.Exp2(-0.6*signal.Log2(frequency)) / (1 + low*low*low*low) / (1 + high*high*high*high)
		sums[0] += all[0][bin]
		sums[1] += all[1][bin]
	}
	for bin := range signal.Bins {
		all[0][bin] /= sums[0]
		all[1][bin] /= sums[1]
	}
	return all
}()

func powerOf(v complex64) float32 { return real(v)*real(v) + imag(v)*imag(v) }

// places are where the bins are in a graph.
var places = func() (all [signal.Bins]float32) {
	for bin := range all {
		all[bin] = 12 * signal.Log2(max(float32(bin), 0.5)*binWidth/40)
	}
	return all
}()

// at is how loud a graph is at a place. Below its first entry it falls by 24 dB an octave.
func (t *graph) at(place float32) float32 {
	if place < 0 {
		return float32(t[0]) + 4*place
	}
	low := min(int(place), len(t)-2)
	part := min(place-float32(low), 1)
	return float32(t[low]) + part*float32(t[low+1]-t[low])
}

// The boxes, each as an even microphone in its reference place hears it. Saved sounds know them by their number.
var boxes = [...]speakerBox{
	{8.5, 0, 0, graph{-127, -127, -127, -124, -118, -113, -107, -101, -95, -88, -82, -76, -70, -64, -58, -52, -46, -40, -35, -30, -25, -22, -19, -17, -15, -14, -13, -12, -10, -9, -8, -7, -5, -3, -1, 0, 1, 2, 3, 3, 3, 4, 4, 5, 6, 7, 8, 9, 9, 8, 7, 5, 8, 12, 14, 14, 13, 13, 11, 10, 11, 12, 13, 14, 15, 16, 20, 19, 12, 6, 4, 5, 9, 11, 11, 13, 14, 17, 18, 18, 16, 22, 26, 25, 18, 9, 17, 21, 19, 10, 0, 2, 7, 9, -15, -16, -19, -22, -24, -27, -29, -33, -36}},                          // 1x8
	{13, 0, 0.6, graph{-98, -92, -86, -79, -74, -71, -68, -64, -60, -56, -50, -46, -44, -41, -38, -35, -31, -28, -25, -21, -18, -14, -11, -9, -8, -6, -4, -2, -3, -2, 0, 1, -1, -2, 2, 4, 3, 3, 5, 5, 6, 6, 3, 3, 2, 2, 3, 0, -5, -3, 2, 1, -1, 1, 0, -1, 2, 6, 10, 16, 19, 16, 17, 19, 15, 10, 8, 9, 16, 20, 20, 17, 16, 10, 5, 7, 7, 14, 17, 19, 25, 29, 24, 14, 10, 11, 11, 5, -3, -4, -2, 0, 3, 8, 3, -2, -6, -9, -14, -17, -22, -26, -30}},                                                // 1x12 open
	{13, 32, 0, graph{-84, -78, -72, -66, -61, -55, -50, -45, -40, -36, -32, -29, -28, -26, -25, -25, -27, -28, -30, -32, -29, -27, -27, -24, -14, -9, -6, -4, -3, -3, -4, -4, -4, -6, -7, -8, -9, -9, -9, -8, -7, -5, 0, 4, 7, 10, 13, 16, 17, 17, 15, 12, 16, 16, 13, 18, 16, 14, 13, 11, 10, 7, 1, -4, -4, -1, 2, 5, 6, 8, 13, 14, 16, 18, 16, 14, 22, 28, 27, 26, 27, 28, 32, 31, 25, 22, 23, 17, 3, -15, -25, -22, -18, -13, -8, -11, -15, -10, -8, -10, -18, -27, -57}},                  // 2x12 closed
	{13, 30, 0, graph{-93, -88, -82, -76, -71, -66, -61, -55, -50, -45, -40, -36, -34, -32, -30, -28, -27, -27, -27, -27, -25, -23, -22, -23, -22, -18, -13, -12, -13, -13, -9, -5, -4, -2, 0, 1, 3, 5, 5, 5, 5, 7, 7, 7, 9, 7, 7, 8, 9, 13, 15, 14, 11, 10, 8, 5, 5, 7, 14, 15, 13, 9, 5, 3, 6, 10, 11, 10, 13, 20, 29, 34, 35, 35, 31, 26, 22, 27, 31, 33, 34, 42, 40, 33, 31, 29, 25, 22, 22, 18, 10, -8, -16, -12, -10, -8, -10, -12, -9, -11, -18, -21, -28}},                             // 4x12 bright
	{16.5, 0, 0, graph{-62, -56, -51, -46, -42, -38, -34, -30, -27, -24, -21, -19, -17, -16, -14, -13, -12, -11, -10, -8, -7, -7, -6, -7, -7, -9, -11, -13, -14, -14, -14, -14, -13, -13, -12, -10, -9, -8, -9, -9, -9, -9, -7, -4, -1, 0, 2, 4, 7, 11, 13, 15, 17, 19, 23, 25, 25, 26, 26, 23, 22, 22, 21, 19, 18, 19, 20, 22, 20, 20, 23, 18, 14, 17, 12, 14, 15, 12, 11, 16, 15, 16, 12, 3, -14, -15, -17, -19, -15, -11, -15, -16, -17, -30, -29, -26, -27, -30, -39, -49, -42, -42, -46}}, // 1x15 bass
	{10.5, 26, 0, graph{-69, -64, -59, -54, -50, -47, -44, -40, -36, -33, -30, -28, -27, -25, -24, -23, -21, -20, -19, -17, -15, -13, -11, -9, -8, -6, -6, -6, -6, -8, -11, -16, -20, -21, -17, -10, -5, -1, 0, 1, 4, 6, 6, 4, 2, -2, 3, 9, 10, 5, 5, 11, 18, 21, 20, 17, 16, 11, 12, 10, 2, 4, 4, 5, 2, 7, 19, 25, 26, 29, 34, 33, 31, 26, 18, 22, 24, 21, 12, 7, 8, 19, 20, 20, 22, 22, 15, 0, -10, -4, -5, -10, -21, -18, -4, 2, -3, -17, -24, -19, -20, -20, -26}},                         // 8x10 bass
	{10.5, 0, 0.5, graph{-127, -125, -119, -113, -107, -101, -96, -89, -83, -77, -70, -65, -59, -54, -49, -45, -41, -38, -36, -34, -32, -30, -28, -25, -20, -12, -5, -1, 1, 4, 5, 5, 4, 3, 2, 1, 1, 0, -1, -1, -2, -2, -2, -1, 0, 2, 4, 6, 6, 6, 8, 10, 10, 10, 12, 14, 13, 12, 11, 11, 11, 11, 13, 16, 15, 11, 11, 16, 20, 25, 28, 28, 32, 31, 20, 8, 7, 9, 26, 32, 32, 33, 31, 31, 31, 28, 18, 3, -13, -12, -2, -2, 11, 17, -21, -24, -25, -28, -29, -30, -33, -34, -38}},                    // 1x10
	{13, 0, 0, graph{-100, -95, -89, -84, -80, -76, -72, -66, -61, -55, -50, -45, -40, -35, -31, -27, -24, -21, -20, -18, -17, -17, -14, -10, -4, 1, 3, 4, 4, 5, 6, 6, 5, 3, 2, 1, 0, -2, -5, -7, -8, -8, -8, -9, -10, -10, -7, -3, 0, 3, 3, 7, 15, 17, 13, 10, 10, 9, 7, 5, 5, 7, 10, 11, 10, 11, 18, 22, 25, 29, 33, 35, 33, 31, 32, 32, 28, 24, 24, 29, 33, 33, 23, 19, 23, 21, 21, 20, 14, 16, 17, 12, 3, 2, 2, 3, 4, 1, -6, -9, -15, -20, -25}},                                           // 1x12 closed
	{13, 34, 0.6, graph{-104, -98, -93, -87, -82, -78, -73, -68, -64, -59, -55, -51, -48, -45, -42, -39, -36, -34, -33, -31, -29, -27, -25, -24, -23, -21, -21, -20, -18, -16, -16, -16, -14, -11, -9, -6, -4, -1, 1, 3, 5, 7, 7, 8, 9, 10, 13, 16, 19, 20, 20, 19, 20, 20, 20, 19, 17, 16, 15, 15, 16, 16, 16, 16, 16, 16, 18, 21, 23, 26, 30, 30, 31, 30, 28, 28, 28, 29, 29, 30, 26, 23, 16, 11, 7, 2, -4, -8, -9, -10, -15, -27, -26, -15, -9, -5, -7, -9, -16, -22, -25, -31, -39}},       // 2x12 open
	{13, 32, 0.5, graph{-107, -102, -97, -92, -87, -83, -79, -75, -70, -66, -61, -57, -53, -48, -44, -39, -34, -30, -26, -21, -17, -13, -10, -9, -8, -8, -9, -9, -8, -7, -8, -10, -10, -10, -11, -12, -11, -10, -8, -6, -4, -3, -3, -3, -5, -10, 7, 18, 21, 20, 19, 19, 21, 21, 20, 15, 11, 11, 11, 6, 0, -5, 3, 10, 12, 13, 15, 16, 22, 25, 26, 21, 12, 6, 18, 27, 32, 33, 27, 20, 18, 36, 37, 30, 17, 3, 7, 9, 4, -8, -4, -6, -13, 4, 9, 3, -2, -3, -11, -13, -19, -24, -29}},                // 2x12 alnico
	{10.5, 28, 0.5, graph{-98, -92, -86, -80, -75, -69, -63, -57, -51, -45, -38, -32, -27, -22, -18, -15, -14, -13, -14, -16, -17, -18, -18, -19, -19, -18, -17, -15, -12, -9, -9, -11, -11, -11, -13, -13, -12, -11, -10, -8, -6, -4, -3, -2, -3, -6, 12, 22, 23, 23, 22, 21, 22, 23, 22, 19, 18, 22, 24, 23, 22, 17, 17, 20, 21, 21, 22, 22, 27, 31, 33, 33, 33, 28, 23, 25, 25, 25, 24, 30, 31, 36, 38, 38, 34, 26, 18, 11, 15, 16, 6, -3, -2, 12, 12, 6, 5, -1, -7, -9, -14, -19, -23}},    // 2x10 open
	{10.5, 28, 0.5, graph{-94, -89, -83, -78, -73, -68, -63, -58, -54, -50, -46, -43, -40, -37, -35, -33, -31, -30, -29, -27, -26, -24, -22, -21, -19, -16, -15, -12, -8, -4, -3, -2, 0, 2, 1, 0, -2, -4, -6, -9, -10, -11, -12, -11, -9, -5, 0, 7, 13, 17, 19, 20, 22, 23, 23, 22, 22, 21, 19, 18, 17, 17, 16, 16, 14, 14, 14, 15, 16, 18, 21, 21, 20, 19, 15, 14, 13, 14, 14, 14, 10, 9, 7, 9, 8, 1, -7, -10, -13, -20, -24, -29, -27, -21, -24, -24, -23, -25, -30, -32, -37, -46, -52}},    // 4x10 open
	{13, 30, 0, graph{-71, -65, -60, -55, -50, -46, -42, -38, -35, -33, -30, -26, -22, -18, -16, -14, -12, -11, -11, -11, -11, -10, -10, -10, -8, -4, -2, 0, 1, 0, -2, -5, -6, -5, -5, -6, -9, -11, -10, -8, -6, -5, -9, -11, -9, -8, 3, 20, 23, 16, 9, 3, 10, 16, 14, 10, 10, 6, 13, 16, 13, 14, 16, 16, 12, 3, 17, 25, 25, 23, 25, 27, 29, 27, 29, 36, 38, 39, 39, 42, 44, 45, 43, 41, 36, 31, 27, 16, -9, -16, -17, -30, -24, -9, -3, -1, -8, -21, -32, -45, -61, -59, -66}},                // 4x12 scooped
	{13, 30, 0, graph{-93, -88, -83, -78, -74, -70, -66, -62, -57, -54, -50, -47, -43, -38, -34, -31, -26, -21, -16, -11, -7, -5, -3, -2, -1, -2, -3, -5, -7, -9, -10, -9, -9, -10, -11, -10, -10, -12, -12, -11, -12, -12, -10, -9, -8, -7, -5, -2, 5, 9, 13, 17, 17, 18, 20, 20, 25, 23, 21, 24, 22, 20, 17, 13, 9, 6, 3, 2, 5, 10, 15, 19, 21, 19, 13, 15, 23, 28, 30, 32, 35, 40, 39, 36, 31, 24, 21, 12, 10, 12, 9, 8, 10, 6, -1, -4, -2, -8, -18, -25, -34, -38, -44}},                   // 4x12 vintage
	{10.5, 27, 0, graph{-71, -66, -61, -56, -51, -47, -44, -40, -38, -35, -33, -32, -30, -29, -27, -24, -22, -20, -18, -16, -14, -13, -12, -11, -10, -9, -9, -8, -7, -6, -4, -3, -2, -2, -2, -2, -3, -5, -7, -9, -10, -11, -11, -10, -10, -8, -6, -3, 0, 3, 6, 9, 12, 16, 21, 26, 29, 30, 29, 27, 26, 26, 26, 26, 26, 27, 28, 28, 26, 26, 28, 29, 33, 37, 39, 42, 42, 40, 37, 35, 34, 38, 42, 49, 55, 53, 46, 37, 32, 33, 31, 22, 18, 26, 19, 13, 8, 4, -1, -7, -11, -16, -22}},                // 2x10 tweeter
	{10.5, 27, 0, graph{-68, -62, -56, -51, -46, -42, -38, -34, -31, -27, -25, -23, -21, -19, -18, -17, -16, -16, -16, -16, -16, -16, -16, -16, -15, -15, -13, -12, -10, -7, -5, -3, -1, 1, 2, 3, 3, 4, 4, 4, 4, 3, 3, 1, -4, -12, -16, -4, 5, 10, 13, 14, 16, 17, 19, 20, 19, 14, 4, 1, 11, 20, 24, 25, 26, 26, 27, 25, 23, 20, 16, 5, 10, 18, 16, 13, 22, 32, 35, 33, 24, 15, 17, 18, 28, 34, 28, 17, 17, 25, 33, 29, 24, 31, 6, 1, -3, -5, -9, -13, -16, -20, -26}},                         // 4x10 horn
	{16.5, 42, 0, graph{-60, -56, -51, -47, -44, -41, -38, -35, -33, -31, -29, -27, -26, -25, -24, -23, -23, -21, -21, -22, -20, -19, -21, -23, -18, -16, -15, -15, -17, -18, -18, -17, -16, -15, -12, -8, -6, -4, -1, 0, 1, 3, 6, 8, 10, 13, 15, 17, 18, 16, 14, 13, 19, 20, 18, 19, 17, 18, 18, 14, 13, 11, 1, -2, 6, 9, 6, 5, 3, 0, 4, 3, 4, 5, 2, 5, 4, 2, -4, -4, -4, -7, -15, -14, -17, -20, -21, -22, -25, -32, -31, -27, -26, -25, -28, -32, -28, -32, -34, -29, -28, -34, -60}},       // 2x15 bass
	{20, 0, 0, graph{-49, -46, -43, -39, -38, -37, -38, -38, -37, -36, -35, -33, -32, -30, -27, -24, -21, -17, -15, -16, -16, -15, -2, -1, -14, -13, -11, -9, -7, -5, -4, -2, 0, -1, 0, 0, -2, -5, -5, -7, -9, -7, -4, -1, 1, 2, 5, 8, 7, 6, 2, 5, 11, 11, 9, 12, 12, 16, 17, 14, 11, 6, 1, 3, 11, 16, 12, 11, 10, 8, 14, 13, 10, 7, -1, 2, 6, 7, 5, 5, 1, 0, 0, 1, -4, -12, -12, -12, -18, -22, -21, -26, -29, -29, -36, -45, -52, -58, -56, -46, -47, -54, -63}},                             // 1x18 bass
}

// rim is what the rim of a cone of 13 cm plays, against its middle.
var rim = graph{10, 10, 10, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 8, 8, 8, 8, 8, 8, 7, 7, 7, 7, 6, 6, 6, 6, 5, 5, 5, 4, 4, 4, 4, 3, 3, 3, 3, 2, 2, 2, 2, 2, 1, 0, -1, -2, -4, -5, -7, -9, -10, -11, -13, -14, -15, -16, -17, -18, -21, -24, -26, -27, -27, -26, -24, -22, -21, -19, -19, -19, -19, -21, -24, -27, -29, -32, -34, -36, -38, -42, -45, -49, -51, -50, -49, -49, -51, -53, -55, -57, -59, -60, -61, -61, -62, -62, -63, -64, -64, -64, -64, -64}

// The microphones.
var capsules = [...]capsule{
	{0.5, 1, graph{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},                                                                                                                               // dynamic
	{0.5, 1, graph{8, 8, 9, 9, 9, 9, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 9, 9, 8, 8, 7, 7, 6, 6, 5, 4, 4, 3, 2, 1, 1, 0, -1, -1, -2, -2, -3, -3, -5, -5, -5, -6, -6, -6, -6, -8, -8, -8, -8, -9, -9, -9, -9, -10, -10, -10, -9, -10, -10, -10, -10, -11, -11, -11, -10, -9, -9, -8, -8, -7, -6, -5, -3, -1, 1, 3, 6, 8, 11, 12, 13, 15, 16, 18, 20, 22, 23, 25, 25, 26, 28, 29, 29, 30, 30, 30, 30, 30, 30, 29, 28, 28}},                                       // condenser
	{0, 1.15, graph{0, 0, 1, 1, 1, 1, 2, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 6, 7, 7, 7, 7, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 7, 7, 6, 6, 5, 5, 4, 4, 3, 3, 2, 2, 1, 1, 0, 0, 0, -1, -1, -1, -1, -2, -2, -2, -1, -2, -2, -2, -1, -2, -2, -2, -3, -2, -3, -3, -4, -3, -4, -4, -4, -5, -6, -8, -9, -10, -12, -13, -15, -17, -18, -20, -21, -24, -25, -27, -28, -30, -32, -33, -35, -38, -40, -41, -44, -46, -47, -48, -48, -48}},                                                // ribbon
	{1, 1.4, graph{24, 24, 24, 24, 24, 24, 24, 24, 24, 23, 23, 22, 22, 21, 21, 20, 20, 19, 16, 15, 14, 12, 10, 9, 7, 6, 4, 2, 1, 0, -3, -4, -6, -6, -6, -7, -7, -7, -8, -8, -7, -6, -5, -4, -3, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 10, 11, 11, 11, 11, 12, 12, 12, 10, 10, 9, 9, 8, 7, 6, 5, 4, 3, 2, 0, -3, -5, -8, -10, -11, -12, -13, -14, -13, -12, -11, -11, -12, -12, -14, -14, -16, -17, -19, -20, -22, -23, -24, -24, -24, -24}},                            // broadcast
	{0.5, 1, graph{28, 28, 28, 28, 28, 28, 28, 28, 28, 27, 26, 25, 24, 23, 22, 21, 20, 18, 17, 15, 14, 12, 11, 9, 8, 6, 5, 3, 2, 0, -1, -3, -4, -6, -7, -8, -9, -10, -12, -13, -14, -15, -15, -16, -16, -17, -17, -18, -18, -18, -17, -17, -17, -17, -16, -16, -16, -15, -14, -13, -12, -11, -10, -9, -8, -7, -6, -5, -4, -3, -2, -1, 1, 3, 5, 7, 9, 10, 11, 13, 14, 12, 10, 9, 7, 3, 0, -4, -7, -9, -11, -13, -14, -16, -17, -19, -20, -22, -23, -24, -24, -24, -24}}, // kick drum
}
