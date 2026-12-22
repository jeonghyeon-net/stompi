// Package effect has the blocks that the sound goes through, and what the
// app needs to know of them to show them.
package effect

import (
	"cmp"
	"slices"
)

// Rate is the number of frames a second, the same for every block.
const Rate = 48000

// Kind is a type of block.
type Kind struct {
	Name       string // in presets: never changed
	Title      string
	Group      string // where the app shows it: dynamics, drive, amplifier, cabinet, equalizer, filter, modulation, pitch, delay, reverb, utility
	About      string // what it does, in a line for the app
	Parameters []Parameter
	Files      string // the folder of the files it loads, or "" for none
	New        func() Block
}

// Parameter is a knob of a block.
type Parameter struct {
	Name     string // in presets: never changed
	Title    string
	Unit     string // dB, ms, Hz, %, BPM, or ""
	Min, Max float32
	Default  float32
	Choices  []string // a switch: Min 0, Max len(Choices)-1
	Log      bool     // a knob for Hz or ms, which turns in ratios
}

// Frames is how many frames the audio loop takes at a time.
const Frames = 32

// Block changes the sound. Process runs in the audio loop: it may not
// allocate, wait, or take a lock. knobs holds the values of the parameters.
type Block interface {
	Process(samples []float32, knobs []float32, context *Context)
}

// Stereo is a block that takes both channels at once, such as a compressor
// that must not move the image. In mono its Process runs. Any other block gets
// a second one of its kind for the right channel, once the sound is stereo.
type Stereo interface {
	ProcessStereo(left, right []float32, knobs []float32, context *Context)
}

// wide makes a block of one that makes stereo out of mono, such as a delay
// that bounces from side to side: the chain is stereo from it on.
func wide(stereo Stereo) Block { return &widened{Stereo: stereo} }

type widened struct {
	Stereo
	right [MaxFrames]float32
}

func (*widened) stereo() bool { return true }

// sided is a block that knows whether it makes stereo, such as one whose file
// may have two channels. Where it does not, it plays one side.
type sided interface{ stereo() bool }

func makesStereo(block Block) bool {
	sided, ok := block.(sided)
	return ok && sided.stereo()
}

// inStereo returns the block when it takes both channels at once.
func inStereo(block Block) (Stereo, bool) {
	stereo, ok := block.(Stereo)
	if sided, is := block.(sided); is && !sided.stereo() {
		return nil, false
	}
	return stereo, ok
}

// Process is what a mono listener hears: both sides at half their level.
func (w *widened) Process(samples, knobs []float32, context *Context) {
	right := w.right[:len(samples)]
	copy(right, samples)
	w.ProcessStereo(samples, right, knobs, context)
	for i := range samples {
		samples[i] = 0.5 * (samples[i] + right[i])
	}
}

func (w *widened) Load(name string, data []byte) error {
	if loader, ok := w.Stereo.(Loader); ok {
		return loader.Load(name, data)
	}
	return nil
}

func (w *widened) holds(knob func(int) float32) (map[any]int, int) {
	if holder, ok := w.Stereo.(holder); ok {
		return holder.holds(knob)
	}
	return nil, 0
}

// Loader is a block that plays from a file, such as a model of an amp or an
// impulse response. Load runs before the block joins the chain.
type Loader interface {
	Load(name string, data []byte) error
}

// Idle returns which knobs of a slot change nothing with the file it plays, or in
// mono.
func (c *Chain) Idle(slot int) []uint32 {
	var block any = c.Slots[slot].Block
	if widened, ok := block.(*widened); ok {
		block = widened.Stereo
	}
	if idler, ok := block.(interface{ idle(stereo bool) []uint32 }); ok {
		return idler.idle(c.stereo(slot))
	}
	return nil
}

// Context is what each block may know of the moment.
type Context struct {
	Tempo float32 // beats a minute
}

var kinds = map[string]*Kind{}

func register(kind *Kind) { kinds[kind.Name] = kind }

// Find returns the kind with a name.
func Find(name string) *Kind { return kinds[name] }

// Kinds returns every kind, by group and title, and those that need a file last
// in their group.
func Kinds() []*Kind {
	all := make([]*Kind, 0, len(kinds))
	for _, kind := range kinds {
		all = append(all, kind)
	}
	slices.SortFunc(all, func(first, second *Kind) int {
		return cmp.Or(cmp.Compare(first.Group, second.Group), cmp.Compare(min(len(first.Files), 1), min(len(second.Files), 1)), cmp.Compare(first.Title, second.Title))
	})
	return all
}

// Defaults returns the values of a kind's knobs when it is new.
func (k *Kind) Defaults() []float32 {
	knobs := make([]float32, len(k.Parameters))
	for i, parameter := range k.Parameters {
		knobs[i] = parameter.Default
	}
	return knobs
}
