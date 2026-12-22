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
	howlMemory = 16  // looks
)

// feedbackStopper looks for a tone that howls: the loudest by far, without the overtones
// that a string has and no overtone of one itself, which grows while the rest does not,
// or stands for seconds. T. van Waterschoot and M. Moonen, "Fifty Years of Acoustic
// Feedback Control" (2011), compare these and other signs. It turns that tone down by a
// narrow filter, a step at a time until the howl stops, and lets it come back later.
type feedbackStopper struct {
	transform   *signal.Transform
	past        [howlSize]float32
	at          int
	half        bool
	waiting     float32
	windowed    []float32
	bins        []float32
	levels      [howlMemory][howlSize / 4]float32 // in dB, up to 6 kHz
	rests       [howlMemory]float32               // in dB, how loud all but the loudest tone is
	look        int
	found       int  // the bin of a tone that may howl
	looks       int  // for how long
	grown       bool // more than the rest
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
	now, most := &f.levels[f.look%howlMemory], 9
	for k := range now {
		i := k&^3<<1 | k&3 // as the transform keeps its bins
		now[k] = 3.0103 * signal.Log2(f.bins[i]*f.bins[i]+f.bins[i+4]*f.bins[i+4]+1e-12)
		if now[k] > now[most] && k >= 9 && k < len(now)-1 {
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
	tone, sensitivity := now[most], knobs[0]/100
	exact := float32(most) + vertex(-now[most-1], -tone, -now[most+1])
	next := beside(now, exact)
	f.rests[f.look%howlMemory] = next
	if tone < -40-20*sensitivity || next > tone-14+8*sensitivity || overtones(now, exact) {
		f.found, f.looks, f.grown = 0, 0, false
		return
	}
	if most < f.found-1 || most > f.found+1 {
		f.looks, f.grown = 0, false
	}
	f.found = most
	f.looks++
	f.grown = f.grown || f.grows(most, next) > 9-6*sensitivity
	// a note that dies slowly is no howl, but a howl that a filter holds already may sink
	frequency, patience, sinking := exact*howlRate/howlSize, 9-int(6*sensitivity), float32(0.05)
	if f.stopping(frequency, knobs[2]) {
		patience, sinking = 5-int(4*sensitivity), 0.5
	}
	if f.stays(most, 3, sinking) && f.stays(most, 5, sinking) && (f.grown && f.looks > patience || f.looks > 180-int(120*sensitivity)) {
		f.looks -= 3
		f.stop(frequency, knobs)
	}
}

// grows returns by how many dB more than the rest a tone has grown of late.
func (f *feedbackStopper) grows(bin int, rest float32) (most float32) {
	now := f.levels[f.look%howlMemory][bin]
	for i := range f.levels {
		past := &f.levels[i]
		most = max(most, now-max(past[bin-1], past[bin], past[bin+1])-max(rest-f.rests[i], 0))
	}
	return most
}

// stopping reports whether a filter turns a tone down already.
func (f *feedbackStopper) stopping(frequency, width float32) bool {
	for i := range f.filters {
		if filter := &f.filters[i]; filter.decibels < 0 && near(filter.frequency, frequency, 0.03*width) {
			return true
		}
	}
	return false
}

// stays reports whether a tone has not become softer in some looks, but for some dB.
func (f *feedbackStopper) stays(bin, looks int, sinking float32) bool {
	past := &f.levels[(f.look+howlMemory-looks)%howlMemory]
	return max(past[bin-1], past[bin], past[bin+1]) < f.levels[f.look%howlMemory][bin]+sinking
}

// peakAbout returns the loudest of the bins around a place.
func peakAbout(levels *[howlSize / 4]float32, at float32, reach int) float32 {
	most, middle := float32(-120), int(at+0.5)
	for k := max(middle-reach, 0); k <= min(middle+reach, len(levels)-1); k++ {
		most = max(most, levels[k])
	}
	return most
}

// beside returns the level of the loudest bin that is neither the tone nor an overtone
// of it, as a speaker that howls at full tilt makes some.
func beside(levels *[howlSize / 4]float32, tone float32) float32 {
	most, overtone := float32(-120), tone
	for k := 5; k < len(levels); k++ {
		if float32(k) > overtone+0.5*tone {
			overtone += tone
		}
		if away := float32(k) - overtone; away < -4 || away > 4 {
			most = max(most, levels[k])
		}
	}
	return most
}

// overtones reports whether a tone has overtones as a string does, or is one: then
// others lie below it and above it at even steps.
func overtones(levels *[howlSize / 4]float32, tone float32) bool {
	loud := peakAbout(levels, tone, 1)
	if peakAbout(levels, 2*tone, 2) > loud-20 || peakAbout(levels, 3*tone, 2) > loud-8 {
		return true
	}
	for parts := 2; parts <= 20 && tone/float32(parts) > 5; parts++ {
		step, count, there := tone/float32(parts), 0, 0
		for k := 1; k <= parts+3; k++ {
			at := step * float32(k)
			if k == parts || at > float32(len(levels)-2)-step {
				continue
			}
			count++
			top := peakAbout(levels, at, 1)
			if top > loud-28 && top > 6+min(levels[int(at-step/2+0.5)], levels[int(at+step/2+0.5)]) {
				there++
			}
		}
		if there >= 2 && 3*there >= 2*count {
			return true
		}
	}
	return false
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
