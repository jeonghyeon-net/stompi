package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "feedback-stopper", Title: "Feedback Stopper", Group: "utility",
		About: "Finds a howl as it starts and cuts out only that note",
		New:   func() Block { return newFeedbackStopper() },
		Parameters: []Parameter{
			percentKnob("sensitivity", "Sensitivity", 0, 50),
			{Name: "depth", Title: "Depth", Unit: "dB", Min: 6, Max: 36, Default: 24},
			{Name: "width", Title: "Width", Unit: "semitones", Min: 0.5, Max: 6, Default: 1.5, Log: true},
			{Name: "hold", Title: "Hold", Unit: "s", Min: 1, Max: 120, Default: 20, Log: true},
		}})
}

const (
	howlSize   = 2048 // every other frame
	howlRate   = Rate / 2
	howlStep   = 512 // of these between two looks
	howlMemory = 8   // looks
)

// feedbackStopper looks for a tone that howls: one without the overtones that a string
// has, which grows or stays where the note of a string dies away. T. van Waterschoot
// and M. Moonen, "Fifty Years of Acoustic Feedback Control" (2011), compare these and
// other signs. It turns that tone down by a narrow filter, a step at a time until the howl
// stops, and lets it come back later.
type feedbackStopper struct {
	transform   *signal.Transform
	past        [howlSize]float32
	at          int
	half        bool
	waiting     float32
	windowed    []float32
	bins        []float32
	levels      [howlMemory][howlSize / 4]float32 // in dB, up to 6 kHz
	look        int
	found       int // the bin of a tone that may howl
	looks       int // for how long
	filters     [8]howlFilter
	left, right [8]*section
}

type howlFilter struct {
	left, right section
	frequency   float32
	decibels    float32
	rest        float32 // seconds until it comes back
}

func newFeedbackStopper() *feedbackStopper {
	stopper := &feedbackStopper{transform: signal.NewTransform(howlSize), windowed: make([]float32, howlSize), bins: make([]float32, howlSize)}
	for i := range stopper.filters {
		filter := &stopper.filters[i]
		filter.frequency = 1000
		stopper.left[i], stopper.right[i] = &filter.left, &filter.right
	}
	for i := range stopper.levels {
		for k := range stopper.levels[i] {
			stopper.levels[i][k] = -120
		}
	}
	return stopper
}

func (f *feedbackStopper) Process(samples, knobs []float32, _ *Context) { f.process(knobs, samples) }

func (f *feedbackStopper) ProcessStereo(left, right, knobs []float32, _ *Context) {
	f.process(knobs, left, right)
}

func (f *feedbackStopper) process(knobs []float32, sides ...[]float32) {
	for i := range sides[0] {
		if f.half = !f.half; f.half {
			f.waiting = center(sides, i)
			continue
		}
		f.past[f.at%howlSize] = 0.5 * (f.waiting + center(sides, i))
		f.at++
		switch f.at % howlStep { // one after another, as no block has time for all
		case 0:
			for i := range f.windowed {
				f.windowed[i] = f.past[(f.at+i)%howlSize] * (1 - signal.Sine((float32(i)+0.5)/howlSize+0.25)) / howlSize
			}
		case howlStep / 4:
			f.transform.Forward(f.bins, f.windowed)
		case howlStep / 2:
			f.listen(knobs)
		}
	}
	quality := 17.3 / knobs[2]
	for i := range f.filters {
		filter := &f.filters[i]
		filter.left.aim(signal.Bell, filter.frequency, quality, filter.decibels)
		filter.right.aim(signal.Bell, filter.frequency, quality, filter.decibels)
	}
	filtered(sides[0], f.left[:]...)
	if len(sides) > 1 {
		filtered(sides[1], f.right[:]...)
	}
}

func (f *feedbackStopper) listen(knobs []float32) {
	f.look++
	now := &f.levels[f.look%howlMemory]
	most := 0
	for k := range now {
		i := k&^3<<1 | k&3 // as the transform keeps its bins
		now[k] = 3.0103 * signal.Log2(f.bins[i]*f.bins[i]+f.bins[i+4]*f.bins[i+4]+1e-12)
		if now[k] > now[most] {
			most = k
		}
	}
	const step = float32(howlStep) / howlRate
	for i := range f.filters {
		if filter := &f.filters[i]; filter.decibels < 0 {
			if filter.rest -= step; filter.rest <= 0 {
				filter.decibels, filter.rest = min(filter.decibels+3, 0), 1
			}
		}
	}
	// the more sensitive, the sooner, the fainter and with the more beside it
	found, sensitivity := 0, knobs[0]/100
	for k := 9; k < len(now)-1; k++ {
		if level := now[k]; level > -40-20*sensitivity && level > now[most]-12 && level >= now[k-1] && level > now[k+1] &&
			(found == 0 || level > now[found]) && f.stays(k) && alone(now, k, 30-15*sensitivity) {
			found = k
		}
	}
	if found == 0 || found < f.found-1 || found > f.found+1 {
		f.found, f.looks = found, 0
		return
	}
	f.found = found
	if f.looks++; f.looks > 12-int(10*sensitivity) {
		f.looks -= 3
		f.stop((float32(found)+vertex(-now[found-1], -now[found], -now[found+1]))*howlRate/howlSize, knobs)
	}
}

// stays reports whether a tone has not become softer of late.
func (f *feedbackStopper) stays(bin int) bool {
	now := f.levels[f.look%howlMemory][bin]
	for i := range f.levels {
		if past := &f.levels[i]; max(past[bin-1], past[bin], past[bin+1]) > now+0.5 {
			return false
		}
	}
	return true
}

// alone reports whether a tone has next to nothing below it whose overtone it could
// be, and no strong overtones itself.
func alone(levels *[howlSize / 4]float32, bin int, pure float32) bool {
	at := float32(bin)
	for i, part := range [6]float32{2, 3, 1. / 3, 1. / 2, 2. / 3, 3. / 2} {
		less := pure
		if i < 2 {
			less = 6 // a speaker that howls at full tilt adds some
		}
		for k := max(int(part*at-0.5), 1); k <= min(int(part*at+1.5), len(levels)-1); k++ {
			if levels[k] > levels[bin]-less {
				return false
			}
		}
	}
	return true
}

// stop turns a tone down by one more step.
func (f *feedbackStopper) stop(frequency float32, knobs []float32) {
	best, reach := &f.filters[0], 0.03*knobs[2]
	for i := range f.filters {
		filter := &f.filters[i]
		if filter.decibels < 0 && near(filter.frequency, frequency, reach) {
			best = filter
			break
		}
		if filter.decibels > best.decibels || filter.decibels == best.decibels && filter.rest < best.rest {
			best = filter
		}
	}
	if !near(best.frequency, frequency, reach) || best.decibels == 0 {
		best.frequency, best.decibels = frequency, 0
		best.left.ready, best.right.ready = best.left.moving, best.right.moving
	}
	best.decibels, best.rest = max(best.decibels-6, -knobs[1]), knobs[3]
}
