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
	Name   string // in presets: never changed
	Title  string
	Group  string // where the app shows it: dynamics, drive, amp, cabinet, eq, filter, modulation, pitch, delay, reverb, utility
	Params []Param
	Files  string // the folder of the files it loads, or "" for none
	New    func() Block
}

// Param is a knob of a block.
type Param struct {
	Name     string // in presets: never changed
	Title    string
	Unit     string // dB, ms, Hz, %, BPM, or ""
	Min, Max float32
	Default  float32
	Choices  []string // a switch: Min 0, Max len(Choices)-1
	Log      bool     // a knob for Hz or ms, which turns in ratios
}

// Block changes the sound. Process runs in the audio loop: it may not
// allocate, wait, or take a lock. p holds the values of the Params.
type Block interface {
	Process(x []float32, p []float32, c *Context)
}

// Loader is a block that plays from a file, such as a model of an amp or an
// impulse response. Load runs before the block joins the chain.
type Loader interface {
	Load(name string, data []byte) error
}

// Context is what each block may know of the moment.
type Context struct {
	Tempo float32 // beats a minute
}

var kinds = map[string]*Kind{}

func register(k *Kind) { kinds[k.Name] = k }

// Find returns the kind with a name.
func Find(name string) *Kind { return kinds[name] }

// Kinds returns every kind, by group and title.
func Kinds() []*Kind {
	all := make([]*Kind, 0, len(kinds))
	for _, k := range kinds {
		all = append(all, k)
	}
	slices.SortFunc(all, func(a, b *Kind) int { return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Title, b.Title)) })
	return all
}

// Defaults returns the values of a kind's knobs when it is new.
func (k *Kind) Defaults() []float32 {
	p := make([]float32, len(k.Params))
	for i, param := range k.Params {
		p[i] = param.Default
	}
	return p
}
