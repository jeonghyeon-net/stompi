// Package effect has the blocks that the sound goes through, and what the
// app needs to know of them to show them.
package effect

import (
	"cmp"
	"math"
	"slices"
	"strings"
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
	Live     bool     // played while the music goes on, such as the switch of a looper: no scene changes it
	Treadle  bool     // what a foot moves on the device that the block is like
	Heavy    bool     // the block gets more or less to do or to prepare: not in a moment, and the same in all scenes
	OffLeast bool     // at its least it does nothing, and says Off instead of a number
	OffMost  bool     // the same at its most
	needs    need
}

// Fit is the value nearest to another one that the knob can have.
func (p Parameter) Fit(value float32) float32 {
	if p.Choices != nil {
		value = float32(math.Round(float64(value)))
	}
	return min(max(value, p.Min), p.Max)
}

// need is the switch without which a knob changes nothing, and the choices of it
// with which it does.
type need struct {
	knob    string
	choices []int
}

// with has a knob need some choices of a switch.
func (p Parameter) with(knob string, choices ...int) Parameter {
	p.needs = need{knob, choices}
	return p
}

func (p Parameter) live() Parameter {
	p.Live = true
	return p
}

func (p Parameter) treadle() Parameter {
	p.Treadle = true
	return p
}

func (p Parameter) heavy() Parameter {
	p.Heavy = true
	return p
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

// Pair is a Loader that can play a second file beside the first one.
type Pair interface {
	LoadSecond(name string, data []byte) error
}

// picky is a block of which some knobs change nothing with the file it plays, in
// mono, or by how others are, in more ways than a need says.
type picky interface {
	works(knob int, stereo bool, knobs func(int) float32) bool
}

// Idle returns which knobs of a slot change nothing as things are, so that the app
// does not show them.
func (c *Chain) Idle(at int) (idle []uint32) {
	slot := c.Slots[at]
	var block any = slot.Block
	if widened, ok := block.(*widened); ok {
		block = widened.Stereo
	}
	picky, _ := block.(picky)
	stereo, all := c.stereo(at), slot.Kind.Parameters
	for i, parameter := range all {
		works := picky == nil || picky.works(i, stereo, slot.Get)
		if i+1 < len(all) && strings.HasPrefix(all[i+1].Name, "sync") { // the tempo sets it
			works = works && slot.Get(i+1) < 0.5
		}
		if needs := parameter.needs; needs.knob != "" {
			other := slices.IndexFunc(all, func(other Parameter) bool { return other.Name == needs.knob })
			works = works && slices.Contains(needs.choices, choice(slot.Get(other), len(all[other].Choices)))
		}
		if !works {
			idle = append(idle, uint32(i))
		}
	}
	return idle
}

// Context is what each block may know of the moment.
type Context struct {
	Tempo float32 // beats a minute
	Off   bool    // the block is off and only rings on: what makes room for the player stays as it is
	Frame int     // the first one of this block of sound since the start, or 0 where nobody counts
	Late  int     // frames from the sound of a block to what the player answers to it
	New   bool    // the block is about to come in: what it hears began before, so it is no stroke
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
