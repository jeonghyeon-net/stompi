// Package neural_amp_modeler plays models of Neural Amp Modeler: the .nam files of versions
// 0.5 to 0.7, as NeuralAmpModelerCore reads them. It plays WaveNets (the A1
// and A2 models with every option of their files, and those that can be made
// slimmer), LSTMs, ConvNets, Linear filters, and sequences and slimmable
// containers of them, of one or two outputs. It plays the models of AIDA-X and
// Proteus too, and their knobs. Models made for another rate than 48 kHz play
// at theirs.
package neural_amp_modeler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Rate is the rate that Process plays at.
const Rate = 48000

// net is a network over blocks of frames.
type net interface {
	// run makes n frames of y of those of x, MaxFrames at most. Rows of x are
	// xs apart and those of y ys. x and y may be the same when there is one row
	// of each.
	run(x []float32, xs int, y []float32, ys, n int)
	inputs() int
	outputs() int
	memory() [][]float32 // that it goes through all the time
	// follow takes the state of another network of the same file, or reports
	// that it cannot. Without another one it only reports.
	follow(net) bool
	// settle brings it to rest, as after a long time of x, one number for each
	// input, and returns what it plays then.
	settle(x []float32) []float32
	// reset brings back the state of rest that settle found.
	reset()
}

// file is a .nam file.
type file struct {
	Version      string          `json:"version"`
	Architecture string          `json:"architecture"`
	Config       json.RawMessage `json:"config"`
	Weights      *int            `json:"weights"` // which of the lists
	SampleRate   float64         `json:"sample_rate"`
	Metadata     struct {
		Loudness    *float32 `json:"loudness"`
		InputLevel  *float32 `json:"input_level_dbu"`
		OutputLevel *float32 `json:"output_level_dbu"`
	} `json:"metadata"`
}

// mostWeights is how many weights a network may have at 48 kHz. A processor of
// the pedal multiplies by 8 of them at most 2.4 billion times a second.
const mostWeights = 400000

var errTooBig = errors.New("the model is too big for the pedal")

// loader is what the files within a file share.
type loader struct {
	lists [][]float32
	rate  float64 // of all of them, or 0 while none has told
	depth int     // of files within files
}

func (l *loader) parse(data []byte) (*file, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if err := version(f.Version); err != nil {
		return nil, err
	}
	if f.Weights != nil && (*f.Weights < 0 || *f.Weights >= len(l.lists)) {
		return nil, errors.New("a model without weights")
	}
	if f.SampleRate > 0 {
		if f.SampleRate < 8000 || f.SampleRate > 768000 {
			return nil, fmt.Errorf("a model for %g Hz", f.SampleRate)
		}
		if l.rate > 0 && l.rate != f.SampleRate {
			return nil, fmt.Errorf("a model for %g Hz within one for %g Hz", f.SampleRate, l.rate)
		}
		l.rate = f.SampleRate
	}
	return &f, nil
}

// build makes the network of a file in each of its sizes, the smallest first.
func (l *loader) build(f *file) (parts []part, err error) {
	defer func() {
		if r := recover(); r == errTooBig {
			parts, err = nil, errTooBig
		} else if r != nil {
			panic(r)
		}
	}()
	if l.depth++; l.depth > 16 {
		return nil, errors.New("too many models within each other")
	}
	defer func() { l.depth-- }()
	parts, err = l.sizes(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Architecture, err)
	}
	for i := range parts {
		if parts[i].loudness == nil {
			parts[i].loudness = f.Metadata.Loudness
		}
	}
	return parts, nil
}

func (l *loader) sizes(f *file) ([]part, error) {
	var w []float32
	if f.Weights != nil {
		w = l.lists[*f.Weights]
	}
	one := func(n net, err error) ([]part, error) { return []part{{net: n, most: 1}}, err }
	switch f.Architecture {
	case "WaveNet":
		return l.waveNet(f.Config, w)
	case "LSTM":
		return one(newLSTM(f.Config, w))
	case "ConvNet":
		return one(newConvNet(f.Config, w))
	case "Linear":
		return one(newLinear(f.Config, w, 1))
	case "Sequential":
		return one(l.sequence(f.Config))
	case "SlimmableContainer":
		return l.container(f.Config)
	}
	return nil, errors.New("not an architecture that is known")
}

// whole makes the network of a file within another, which plays in full.
func (l *loader) whole(data []byte) (net, error) {
	f, err := l.parse(data)
	if err != nil {
		return nil, err
	}
	parts, err := l.build(f)
	if err != nil {
		return nil, err
	}
	return parts[len(parts)-1].net, nil
}

func (l *loader) container(config json.RawMessage) (parts []part, err error) {
	var c struct {
		Models []struct {
			MaxValue float64         `json:"max_value"`
			Model    json.RawMessage `json:"model"`
		} `json:"submodels"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if len(c.Models) == 0 {
		return nil, errors.New("a container without models")
	}
	for i, s := range c.Models {
		if i > 0 && s.MaxValue <= c.Models[i-1].MaxValue || i == len(c.Models)-1 && s.MaxValue < 1 {
			return nil, errors.New("the models of the container are out of order")
		}
		f, err := l.parse(s.Model)
		if err != nil {
			return nil, fmt.Errorf("model %d of the container: %w", i, err)
		}
		all, err := l.build(f)
		if errors.Is(err, errTooBig) && i > 0 {
			break // the smaller ones play
		}
		if err != nil {
			return nil, fmt.Errorf("model %d of the container: %w", i, err)
		}
		p := all[len(all)-1]
		p.most = s.MaxValue
		parts = append(parts, p)
	}
	return parts, nil
}

func version(v string) error {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return fmt.Errorf("the version %q of the model is not one", v)
	}
	var n [3]int
	for i, p := range parts {
		var err error
		if n[i], err = strconv.Atoi(p); err != nil {
			return fmt.Errorf("the version %q of the model is not one", v)
		}
	}
	if n[0] != 0 || n[1] < 5 || n[1] > 7 {
		return fmt.Errorf("models of version %s are not supported, only 0.5 to 0.7", v)
	}
	return nil
}

// Model is a model loaded from a .nam file. Process and SetSize run in the
// audio loop: they do not allocate, wait or lock.
type Model struct {
	parts  []part // its sizes, smallest first
	knobs  []float32
	aims   [2]float32 // of the knobs, which go there in 50 ms
	active int
	level  [2]*float32       // dBu of full scale at the input and the output
	in     *signal.Converter // to the rate of the model, or nil
	out    [2]*signal.Converter
	buffer [2][]float32
}

type part struct {
	net      net
	most     float64 // of the size that chooses it
	loudness *float32
	rest     []float32
}

// Load reads the file of a model, whatever its format, and brings the model
// to rest, as after silence.
func Load(data []byte) (m *Model, err error) {
	defer func() {
		if r := recover(); r != nil {
			m, err = nil, fmt.Errorf("a broken model: %v", r)
		}
	}()
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\ufeff")))
	if len(data) == 0 || data[0] != '{' {
		return nil, errUnknown
	}
	data, lists, err := lift(data)
	if err != nil {
		return nil, err
	}
	l := &loader{lists: lists}
	network, err := l.foreign(data)
	if err != nil {
		return nil, err
	}
	if network != nil {
		m = &Model{parts: []part{{net: network, most: 1}}, knobs: make([]float32, network.inputs()-1)}
	} else if m, err = l.model(data); err != nil {
		return nil, err
	}
	if l.rate > 0 && l.rate != Rate {
		if m.in, err = signal.NewConverter(Rate, int(l.rate)); err != nil {
			return nil, err
		}
	}
	rest := make([]float32, 1+len(m.knobs))
	for i := range m.knobs {
		m.knobs[i], m.aims[i], rest[1+i] = 0.5, 0.5, 0.5
	}
	for i, p := range m.parts {
		if p.net.inputs() != len(rest) || p.net.outputs() > 2 || p.net.outputs() != m.parts[0].net.outputs() {
			return nil, errors.New("only models of one input and one or two outputs are supported")
		}
		m.parts[i].rest = p.net.settle(rest)
		for _, v := range m.parts[i].rest {
			if v-v != 0 {
				return nil, errors.New("a broken model: it plays what is no number")
			}
		}
	}
	if m.in != nil {
		for i := range m.Outputs() {
			m.buffer[i] = make([]float32, chunk*int(l.rate)/Rate+1)
			m.out[i], _ = signal.NewConverter(int(l.rate), Rate)
		}
	}
	m.active = len(m.parts) - 1
	gentle.Rest()
	m.Reset()
	return m, nil
}

var errUnknown = errors.New("the pedal plays the models of NAM, AIDA-X and Proteus, and this is none of them: " +
	"a snapshot, say, plays only in the program that made it")

// foreign makes the network of a file that is no .nam file, which what it
// holds tells, or returns nil.
func (l *loader) foreign(data []byte) (net, error) {
	var file struct {
		Architecture json.RawMessage `json:"architecture"`
		Layers       json.RawMessage `json:"layers"`
		States       json.RawMessage `json:"state_dict"`
		Variables    json.RawMessage `json:"variables"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("a broken model: %w", err)
	}
	switch {
	case file.Architecture != nil:
		return nil, nil
	case file.Layers != nil:
		return l.aidaX(data)
	case file.States != nil:
		return l.proteus(data)
	case file.Variables != nil:
		return l.olderWaveNet(data)
	}
	return nil, errUnknown
}

// model reads a .nam file.
func (l *loader) model(data []byte) (*Model, error) {
	f, err := l.parse(data)
	if err != nil {
		return nil, err
	}
	m := &Model{level: [2]*float32{f.Metadata.InputLevel, f.Metadata.OutputLevel}}
	if f.Architecture == "Linear" && f.Weights != nil && l.rate > 0 && l.rate != Rate {
		// a response needs no rate of its own
		n, err := newLinear(f.Config, l.lists[*f.Weights], l.rate/Rate)
		if err != nil {
			return nil, err
		}
		m.parts = []part{{net: n, most: 1, loudness: f.Metadata.Loudness}}
		l.rate = Rate
		return m, nil
	}
	m.parts, err = l.build(f)
	return m, err
}

// chunk is the frames that a model of another rate gets at a time.
const chunk = 64

// Process puts a block of frames through the model, in place. A model of two
// outputs puts the second in right, which is nil for the others.
func (m *Model) Process(x, right []float32) {
	n := m.parts[m.active].net
	if m.in == nil {
		for len(x) > 0 {
			b := min(len(x), MaxFrames)
			m.play(n, x[:b], x[:b], right)
			if x = x[b:]; right != nil {
				right = right[b:]
			}
		}
		return
	}
	for len(x) > 0 {
		b := min(len(x), chunk)
		all := m.buffer[0][:m.in.Process(m.buffer[0], x[:b])]
		for at := 0; at < len(all); at += MaxFrames {
			some := all[at:min(at+MaxFrames, len(all))]
			if right != nil {
				m.play(n, some, some, m.buffer[1][at:])
			} else {
				m.play(n, some, some, nil)
			}
		}
		m.out[0].Process(x[:b], all)
		if x = x[b:]; right != nil {
			m.out[1].Process(right[:b], m.buffer[1][:len(all)])
			right = right[b:]
		}
	}
}

func (m *Model) play(n net, x, y, right []float32) {
	if len(m.knobs) > 0 {
		var all [3 * MaxFrames]float32 // the sound and then the knobs
		copy(all[:], x)
		for i := range m.knobs {
			for t := range x {
				m.knobs[i] += min(max(m.aims[i]-m.knobs[i], -1.0/2400), 1.0/2400)
				all[(1+i)*MaxFrames+t] = m.knobs[i]
			}
		}
		n.run(all[:], MaxFrames, y, 0, len(x))
		return
	}
	if right == nil {
		n.run(x, 0, y, 0, len(x))
		return
	}
	var both [2 * MaxFrames]float32
	n.run(x, 0, both[:], MaxFrames, len(x))
	copy(y, both[:len(x)])
	copy(right, both[MaxFrames:MaxFrames+len(x)])
}

// Knobs is how many knobs of the amp the model was captured with, up to 2: the
// gain and the tone.
func (m *Model) Knobs() int { return len(m.knobs) }

// Turn turns a knob, from 0 to 1.
func (m *Model) Turn(knob int, v float32) { m.aims[knob] = min(max(v, 0), 1) }

// Fit leaves out the sizes that would keep a processor busy for longer than a
// share of the time. It reports whether any are left.
func (m *Model) Fit(share float64) bool {
	for i := len(m.parts) - 1; i >= 0; i-- {
		gentle.Rest()
		m.active, m.parts = i, m.parts[:i+1]
		m.Reset()
		if m.cost() <= share {
			m.Reset()
			return true
		}
	}
	return false
}

// cost measures the share of its time that a processor needs for the model.
func (m *Model) cost() float64 {
	const blocks = 8 // the work of some is more than that of others
	var x, right [MaxFrames]float32
	var second []float32
	if m.Outputs() == 2 {
		second = right[:]
	}
	least := time.Hour
	for range 4 { // while others may use the processor
		gentle.Rest()
		start := time.Now()
		for range blocks {
			m.Process(x[:], second)
		}
		least = min(least, time.Since(start))
	}
	return least.Seconds() * Rate / (blocks * MaxFrames)
}

// Reset brings the model to rest, as after silence.
func (m *Model) Reset() {
	p := m.parts[m.active]
	p.net.reset()
	if m.in != nil {
		m.in.Settle(0)
		for i, v := range p.rest {
			m.out[i].Settle(v)
		}
	}
}

// Outputs is 1, or 2 for a model in stereo.
func (m *Model) Outputs() int { return m.parts[0].net.outputs() }

// Sizes is how many sizes the model plays in.
func (m *Model) Sizes() int { return len(m.parts) }

// SetSize chooses the size of a model that is slimmable, from 0 for the
// smallest to 1 for the largest. A size that comes in starts at rest.
func (m *Model) SetSize(v float64) {
	if i := m.Size(v); i != m.active {
		m.active = i
		m.Reset()
	}
}

// Size returns which of the Sizes SetSize would choose.
func (m *Model) Size(v float64) int {
	for i, p := range m.parts {
		if v < p.most {
			return i
		}
	}
	return len(m.parts) - 1
}

// Memory is what a size of the model goes through all the time. The weights may be
// those of other models too.
func (m *Model) Memory(size float64) [][]float32 { return m.parts[m.Size(size)].net.memory() }

// Follows reports whether the model can Follow another one.
func (m *Model) Follows() bool {
	for _, p := range m.parts {
		if !p.net.follow(nil) {
			return false
		}
	}
	return true
}

// Follow takes the state of another model of the same file.
func (m *Model) Follow(other *Model) {
	m.active, m.aims = other.active, other.aims
	copy(m.knobs, other.knobs)
	m.parts[m.active].net.follow(other.parts[m.active].net)
	if m.in != nil {
		m.in.Follow(other.in)
		for i := range m.Outputs() {
			m.out[i].Follow(other.out[i])
		}
	}
}

// Loudness is how loud the model plays, in dB, if its file says. The models
// of a container may each say: then the one playing does.
func (m *Model) Loudness() (float32, bool) { return known(m.parts[m.active].loudness) }

// Rest is what an output of the model plays at rest: its biases make it other
// than 0.
func (m *Model) Rest(output int) float32 { return m.parts[m.active].rest[output] }

// Delay finds how many frames after the input the output comes, and whether as
// it is, 1, or upside down, -1, for a dry sound to be mixed with it. It plays
// noise for that, and leaves the model at rest.
func (m *Model) Delay() (frames int, sign float32) {
	const most, n = 64, 1024
	x, y, right := make([]float32, n), make([]float32, n), make([]float32, n)
	seed := uint32(1)
	for i := range x {
		seed = seed*1664525 + 1013904223
		x[i] = 0.05 * float32(int32(seed)) / (1 << 31)
	}
	copy(y, x)
	if m.Outputs() == 1 {
		right = nil
	}
	gentle.Rest()
	m.Process(y, right)
	m.Reset()
	var best float32
	sign = 1
	for d := range most {
		var sum float32
		for i := most; i < n; i++ {
			sum += (y[i] - m.Rest(0)) * x[i-d]
		}
		if sum > best || -sum > best {
			best, frames, sign = max(sum, -sum), d, 1
			if sum < 0 {
				sign = -1
			}
		}
	}
	return frames, sign
}

// InputLevel is the level in dBu of a full scale input when the model was
// made, if its file says.
func (m *Model) InputLevel() (float32, bool) { return known(m.level[0]) }

// OutputLevel is the level in dBu of a full scale output.
func (m *Model) OutputLevel() (float32, bool) { return known(m.level[1]) }

func known(v *float32) (float32, bool) {
	if v == nil {
		return 0, false
	}
	return *v, true
}
