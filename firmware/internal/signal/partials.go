package signal

import "math"

// Partials takes a sound apart into narrow bands and finds the partials of all
// strings in them, so that a Shifted may play each at another pitch. It is a
// phase vocoder made of filters. A band is four complex resonators in a row,
// which hears some 50 ms, longer than any delay a player would bear, so another
// voice has to play the attack.
//
// The bands around a partial all move at its frequency, not at their own. So a
// partial ends where the bands below it turn slower than their own frequency
// and those above faster: H. Kawahara et al., "Fixed point analysis of
// frequency to instantaneous frequency mapping" (1999). That tells two strings
// apart that make one peak only.
type Partials struct {
	fours   []fourBands
	trace   [][stretch][2][4]float32 // what each band did in the last stretch
	level   []float32                // the power of each band, which falls slowly
	regions []region
	halves  Twice
	centers []float32 // in radians a frame of the bands
	turns   []float32 // the phase that each band adds to a wave at its center
	delays  []float32 // and to one a radian a frame higher
}

// Stretch is how many frames Partials and Shifted take at once. The bands run
// at half the rate.
const (
	Stretch = 32
	stretch = Stretch / 2
)

type fourBands struct {
	pole, gain [2][4]float32
	//nolint:unused // for the kernels alone
	stages [4][2][4]float32
	back   [2][4]float32 // what a wave at the center turns in a stretch, backwards
	//nolint:unused
	before [2][4]float32 // the band a stretch ago
	moved  [2][4]float32 // how it turned against its center, smoothed
}

// region is where the bands belong to one partial.
type region struct {
	from, to, top int     // the first band, the one after the last, and the loudest
	pace          float32 // radians a frame of the bands
}

// NewPartials makes the bands.
func NewPartials() *Partials {
	partials := &Partials{}
	const rate = Rate / 2
	turn := 0.0
	var widths []float64
	for frequency := 30.0; frequency < 10400 || len(widths)%4 > 0; {
		width := 7 + 0.007*frequency + 0.03*max(frequency-1200, 0)
		delay := 2.4 / (2 * math.Pi * width) * rate // just before the ring of the band is loudest
		if count := len(partials.centers); count > 0 {
			turn -= (2*math.Pi*frequency/rate - float64(partials.centers[count-1])) * delay
		}
		widths = append(widths, width)
		partials.centers = append(partials.centers, float32(2*math.Pi*frequency/rate))
		partials.turns = append(partials.turns, float32(math.Remainder(turn, 2*math.Pi)))
		partials.delays = append(partials.delays, float32(delay))
		frequency += 0.8 * width
	}
	count := len(widths)
	poles, gains := make([]complex128, count), make([]complex128, count)
	for i, width := range widths {
		sine, cosine := math.Sincos(float64(partials.centers[i]))
		radius := math.Exp(-2 * math.Pi * width / rate)
		poles[i] = complex(radius*cosine, radius*sine)
		sine, cosine = math.Sincos(float64(partials.turns[i]))
		gains[i] = complex(math.Pow(1-radius, 4), 0) * complex(cosine, sine)
	}
	// so that all of them together are as loud as the sound at each center
	for range 4 {
		scale := make([]float64, count)
		for i, center := range partials.centers {
			sine, cosine := math.Sincos(float64(center))
			var sum complex128
			for j := range poles {
				one := 1 / (1 - poles[j]*complex(cosine, -sine))
				sum += gains[j] * one * one * one * one
			}
			scale[i] = 1 / math.Hypot(real(sum), imag(sum))
		}
		for i := range gains {
			gains[i] *= complex(scale[i], 0)
		}
	}
	partials.fours = make([]fourBands, count/4)
	partials.trace = make([][stretch][2][4]float32, count/4)
	partials.level = make([]float32, count)
	partials.regions = make([]region, 0, count)
	for i := range count {
		four, place := &partials.fours[i/4], i%4
		sine, cosine := math.Sincos(float64(partials.centers[i]) * stretch)
		for part, v := range [2]float64{cosine, -sine} {
			four.back[part][place] = float32(v)
		}
		four.pole[0][place], four.pole[1][place] = float32(real(poles[i])), float32(imag(poles[i]))
		// twice, since a band has only the half of a wave that turns forwards
		four.gain[0][place], four.gain[1][place] = float32(2*real(gains[i])), float32(2*imag(gains[i]))
	}
	return partials
}

// Listen takes the next stretch of a sound.
func (p *Partials) Listen(samples *[Stretch]float32) {
	var halved [stretch]float32
	p.halves.Down(halved[:], samples[:])
	resonate(&p.fours[0], &p.trace[0], len(p.fours), &halved)
	follow(&p.fours[0], &p.trace[0], len(p.fours), &p.level[0], smoothing)
	p.divide()
}

// smoothing is the part of the way that levels and frequencies go in a stretch:
// 30 ms in all, longer than two strings beat.
const smoothing = 0.022

// divide finds the regions.
func (p *Partials) divide() {
	p.regions = p.regions[:0]
	from, top := 0, 0
	for i, level := range p.level {
		if level > p.level[top] {
			top = i
		}
		if i+1 < len(p.level) && (p.fours[i/4].moved[1][i%4] > 0 || p.fours[(i+1)/4].moved[1][(i+1)%4] <= 0) {
			continue
		}
		four := &p.fours[top/4]
		tangent := four.moved[1][top%4] / (max(four.moved[0][top%4], 0) + 1e-20)
		tangent = min(max(tangent, -1), 1)
		square := tangent * tangent
		angle := tangent * (15 + 4*square) / (15 + 9*square)
		p.regions = append(p.regions, region{from: from, to: i + 1, top: top, pace: p.centers[top] + angle/stretch})
		from, top = i+1, i+1
	}
}

// Partial is one of a string: how fast it swings, in Hz, and how loud, as a power.
type Partial struct{ Frequency, Power float32 }

// Found appends the partials of the last stretch to others, from the lowest up.
func (p *Partials) Found(others []Partial) []Partial {
	for _, region := range p.regions {
		others = append(others, Partial{region.pace * Rate / (4 * math.Pi), p.level[region.top]})
	}
	return others
}

// Shifted plays Partials at another pitch: it turns all bands of a partial on
// together, as far as the partial has to go: J. Laroche and M. Dolson, "New
// phase-vocoder techniques for pitch-shifting, harmonizing and other exotic
// effects" (1999).
type Shifted struct {
	turned  []fourTurns
	doubles Twice
}

type fourTurns struct{ now, step [2][4]float32 }

// NewShifted makes a voice for partials.
func NewShifted(partials *Partials) *Shifted {
	return &Shifted{turned: make([]fourTurns, len(partials.fours))}
}

// Align sets the phases so that the next stretch begins where a sound is that is
// played at a ratio and was some frames ago when the last stretch ended.
func (s *Shifted) Align(partials *Partials, ago, ratio float32) {
	for _, region := range partials.regions {
		pace, top := region.pace, region.top
		phase := pace/2*(Stretch-2-ago) + lag(pace) + lag(pace*ratio) - partials.turns[top] + partials.delays[top]*(pace-partials.centers[top])
		sine, cosine := math.Sincos(float64(phase))
		for i := region.from; i < region.to; i++ {
			four := &s.turned[i/4]
			four.now[0][i%4], four.now[1][i%4] = float32(cosine), float32(sine)
		}
	}
}

// lag is how far a wave falls behind, in radians, on its way to half the rate or
// back.
func lag(pace float32) float32 { return pace * (1.8 + 0.1*pace*pace) }

// Play plays the last stretch that the partials have heard.
func (s *Shifted) Play(out *[Stretch]float32, partials *Partials, ratio float32) {
	for _, region := range partials.regions {
		// a turn, from the tangent of half its angle
		x := 0.5 * (ratio - 1) * region.pace
		square := x * x
		tangent := x * (945 - square*(105-square)) / (945 - square*(420-15*square))
		scale := 1 / (1 + tangent*tangent)
		cosine, sine := (1-tangent*tangent)*scale, 2*tangent*scale
		top := &s.turned[region.top/4]
		a, b := top.now[0][region.top%4], top.now[1][region.top%4]
		for i := region.from; i < region.to; i++ {
			four, j := &s.turned[i/4], i%4
			x, y := four.now[0][j], four.now[1][j]
			// drawn to the loudest band, as a wave across all has one phase
			pull := (b*x - a*y) * (0.05 / stretch)
			four.step[0][j], four.step[1][j] = cosine-pull*sine, sine+pull*cosine
			size := 1.5 - 0.5*(x*x+y*y)
			four.now[0][j], four.now[1][j] = size*x, size*y
		}
	}
	// what would come out above half the rate of the bands stays silent
	count := len(s.turned)
	for count > 1 && partials.centers[4*count-4]*ratio > 2.8 {
		count--
	}
	var halved [stretch]float32
	revolve(&s.turned[0], &partials.trace[0], count, &halved)
	s.doubles.Up(out[:], halved[:])
}

// These are in partials_arm64.s. resonate moves the bands on and writes down what
// they do; follow learns their levels and how they turn, once a stretch; revolve
// sums up what they did, each turned on by its step from frame to frame.

//go:noescape
func resonate(fours *fourBands, trace *[stretch][2][4]float32, count int, samples *[stretch]float32)

//go:noescape
func follow(fours *fourBands, trace *[stretch][2][4]float32, count int, level *float32, part float32)

//go:noescape
func revolve(fours *fourTurns, trace *[stretch][2][4]float32, count int, out *[stretch]float32)
