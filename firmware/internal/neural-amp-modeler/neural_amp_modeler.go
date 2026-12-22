// Package neural_amp_modeler plays models of Neural Amp Modeler: the .nam files
// of versions 0.5 to 0.7, as NeuralAmpModelerCore reads them. It plays WaveNets
// (the A1 and A2 models with every option of their files, and those that can be
// made slimmer), LSTMs, ConvNets, Linear filters, and sequences and slimmable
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

// neuralNetwork is a network over blocks of frames.
type neuralNetwork interface {
	// run makes the output of the input, MaxFrames at most. Their rows are
	// inputStep and outputStep apart. They may be the same when there is one row
	// of each.
	run(input []float32, inputStep int, output []float32, outputStep, count int)
	inputs() int
	outputs() int
	memory() [][]float32 // that it goes through all the time
	// follow takes the state of another network of the same file, or reports
	// that it cannot. Without another one it only reports.
	follow(neuralNetwork) bool
	// settle brings it to rest, as after a long time of input, one number for each
	// input, and returns what it plays then.
	settle(input []float32) []float32
	// reset brings back the state of rest that settle found.
	reset()
}

// file is a .nam file.
type file struct {
	Version       string          `json:"version"`
	Architecture  string          `json:"architecture"`
	Configuration json.RawMessage `json:"config"`
	Weights       *int            `json:"weights"` // which of the lists
	SampleRate    float64         `json:"sample_rate"`
	Metadata      struct {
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
	var file file
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if err := version(file.Version); err != nil {
		return nil, err
	}
	if file.Weights != nil && (*file.Weights < 0 || *file.Weights >= len(l.lists)) {
		return nil, errors.New("a model without weights")
	}
	if file.SampleRate > 0 {
		if file.SampleRate < 8000 || file.SampleRate > 768000 {
			return nil, fmt.Errorf("a model for %g Hz", file.SampleRate)
		}
		if l.rate > 0 && l.rate != file.SampleRate {
			return nil, fmt.Errorf("a model for %g Hz within one for %g Hz", file.SampleRate, l.rate)
		}
		l.rate = file.SampleRate
	}
	return &file, nil
}

// build makes the network of a file in each of its sizes, the smallest first.
func (l *loader) build(file *file) (parts []part, err error) {
	defer func() {
		if reason := recover(); reason == errTooBig {
			parts, err = nil, errTooBig
		} else if reason != nil {
			panic(reason)
		}
	}()
	if l.depth++; l.depth > 16 {
		return nil, errors.New("too many models within each other")
	}
	defer func() { l.depth-- }()
	parts, err = l.sizes(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.Architecture, err)
	}
	for i := range parts {
		if parts[i].loudness == nil {
			parts[i].loudness = file.Metadata.Loudness
		}
	}
	return parts, nil
}

func (l *loader) sizes(file *file) ([]part, error) {
	var weights []float32
	if file.Weights != nil {
		weights = l.lists[*file.Weights]
	}
	one := func(network neuralNetwork, err error) ([]part, error) {
		return []part{{network: network, most: 1}}, err
	}
	switch file.Architecture {
	case "WaveNet":
		return l.waveNet(file.Configuration, weights)
	case "LSTM":
		return one(loadLongShortTermMemory(file.Configuration, weights))
	case "ConvNet":
		return one(newConvolutionNetwork(file.Configuration, weights))
	case "Linear":
		return one(newLinear(file.Configuration, weights, 1))
	case "Sequential":
		return one(l.sequence(file.Configuration))
	case "SlimmableContainer":
		return l.container(file.Configuration)
	}
	return nil, errors.New("not an architecture that is known")
}

// whole makes the network of a file within another, which plays in full.
func (l *loader) whole(data []byte) (neuralNetwork, error) {
	file, err := l.parse(data)
	if err != nil {
		return nil, err
	}
	parts, err := l.build(file)
	if err != nil {
		return nil, err
	}
	return parts[len(parts)-1].network, nil
}

func (l *loader) container(configuration json.RawMessage) (parts []part, err error) {
	var settings struct {
		Models []struct {
			MaxValue float64         `json:"max_value"`
			Model    json.RawMessage `json:"model"`
		} `json:"submodels"`
	}
	if err := json.Unmarshal(configuration, &settings); err != nil {
		return nil, err
	}
	if len(settings.Models) == 0 {
		return nil, errors.New("a container without models")
	}
	for i, submodel := range settings.Models {
		if i > 0 && submodel.MaxValue <= settings.Models[i-1].MaxValue || i == len(settings.Models)-1 && submodel.MaxValue < 1 {
			return nil, errors.New("the models of the container are out of order")
		}
		file, err := l.parse(submodel.Model)
		if err != nil {
			return nil, fmt.Errorf("model %d of the container: %w", i, err)
		}
		all, err := l.build(file)
		if errors.Is(err, errTooBig) && i > 0 {
			break // the smaller ones play
		}
		if err != nil {
			return nil, fmt.Errorf("model %d of the container: %w", i, err)
		}
		part := all[len(all)-1]
		part.most = submodel.MaxValue
		parts = append(parts, part)
	}
	return parts, nil
}

func version(text string) error {
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return fmt.Errorf("the version %q of the model is not one", text)
	}
	var numbers [3]int
	for i, p := range parts {
		var err error
		if numbers[i], err = strconv.Atoi(p); err != nil {
			return fmt.Errorf("the version %q of the model is not one", text)
		}
	}
	if numbers[0] != 0 || numbers[1] < 5 || numbers[1] > 7 {
		return fmt.Errorf("models of version %s are not supported, only 0.5 to 0.7", text)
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
	network  neuralNetwork
	most     float64 // of the size that chooses it
	loudness *float32
	rest     []float32
}

// Load reads the file of a model, whatever its format, and brings the model
// to rest, as after silence.
func Load(data []byte) (model *Model, err error) {
	defer func() {
		if reason := recover(); reason != nil {
			model, err = nil, fmt.Errorf("a broken model: %v", reason)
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
	loader := &loader{lists: lists}
	network, err := loader.foreign(data)
	if err != nil {
		return nil, err
	}
	if network != nil {
		model = &Model{parts: []part{{network: network, most: 1}}, knobs: make([]float32, network.inputs()-1)}
	} else if model, err = loader.model(data); err != nil {
		return nil, err
	}
	if loader.rate > 0 && loader.rate != Rate {
		if model.in, err = signal.NewConverter(Rate, int(loader.rate)); err != nil {
			return nil, err
		}
	}
	rest := make([]float32, 1+len(model.knobs))
	for i := range model.knobs {
		model.knobs[i], model.aims[i], rest[1+i] = 0.5, 0.5, 0.5
	}
	for i, part := range model.parts {
		if part.network.inputs() != len(rest) || part.network.outputs() > 2 || part.network.outputs() != model.parts[0].network.outputs() {
			return nil, errors.New("only models of one input and one or two outputs are supported")
		}
		model.parts[i].rest = part.network.settle(rest)
		for _, v := range model.parts[i].rest {
			if v-v != 0 {
				return nil, errors.New("a broken model: it plays what is no number")
			}
		}
	}
	if model.in != nil {
		for i := range model.Outputs() {
			model.buffer[i] = make([]float32, chunk*int(loader.rate)/Rate+1)
			model.out[i], _ = signal.NewConverter(int(loader.rate), Rate)
		}
	}
	model.active = len(model.parts) - 1
	gentle.Rest()
	model.Reset()
	return model, nil
}

var errUnknown = errors.New("the pedal plays the models of Neural Amp Modeler, AIDA-X and Proteus, and this is none of them: " +
	"a snapshot, say, plays only in the program that made it")

// foreign makes the network of a file that is no .nam file, which what it
// holds tells, or returns nil.
func (l *loader) foreign(data []byte) (neuralNetwork, error) {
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
	file, err := l.parse(data)
	if err != nil {
		return nil, err
	}
	model := &Model{level: [2]*float32{file.Metadata.InputLevel, file.Metadata.OutputLevel}}
	if file.Architecture == "Linear" && file.Weights != nil && l.rate > 0 && l.rate != Rate {
		// a response needs no rate of its own
		linear, err := newLinear(file.Configuration, l.lists[*file.Weights], l.rate/Rate)
		if err != nil {
			return nil, err
		}
		model.parts = []part{{network: linear, most: 1, loudness: file.Metadata.Loudness}}
		l.rate = Rate
		return model, nil
	}
	model.parts, err = l.build(file)
	return model, err
}

// chunk is the frames that a model of another rate gets at a time.
const chunk = 64

// Process puts a block of frames through the model, in place. A model of two
// outputs puts the second in right, which is nil for the others.
func (m *Model) Process(input, right []float32) {
	network := m.parts[m.active].network
	if m.in == nil {
		for len(input) > 0 {
			b := min(len(input), MaxFrames)
			m.play(network, input[:b], input[:b], right)
			if input = input[b:]; right != nil {
				right = right[b:]
			}
		}
		return
	}
	for len(input) > 0 {
		count := min(len(input), chunk)
		all := m.buffer[0][:m.in.Process(m.buffer[0], input[:count])]
		for at := 0; at < len(all); at += MaxFrames {
			some := all[at:min(at+MaxFrames, len(all))]
			if right != nil {
				m.play(network, some, some, m.buffer[1][at:])
			} else {
				m.play(network, some, some, nil)
			}
		}
		m.out[0].Process(input[:count], all)
		if input = input[count:]; right != nil {
			m.out[1].Process(right[:count], m.buffer[1][:len(all)])
			right = right[count:]
		}
	}
}

func (m *Model) play(network neuralNetwork, input, output, right []float32) {
	if len(m.knobs) > 0 {
		var all [3 * MaxFrames]float32 // the sound and then the knobs
		copy(all[:], input)
		for i := range m.knobs {
			for t := range input {
				m.knobs[i] += min(max(m.aims[i]-m.knobs[i], -1.0/2400), 1.0/2400)
				all[(1+i)*MaxFrames+t] = m.knobs[i]
			}
		}
		network.run(all[:], MaxFrames, output, 0, len(input))
		return
	}
	if right == nil {
		network.run(input, 0, output, 0, len(input))
		return
	}
	var both [2 * MaxFrames]float32
	network.run(input, 0, both[:], MaxFrames, len(input))
	copy(output, both[:len(input)])
	copy(right, both[MaxFrames:MaxFrames+len(input)])
}

// Knobs is how many knobs of the amp the model was captured with, up to 2: the
// gain and the tone.
func (m *Model) Knobs() int { return len(m.knobs) }

// Turn turns a knob, from 0 to 1.
func (m *Model) Turn(knob int, value float32) { m.aims[knob] = min(max(value, 0), 1) }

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
	var left, right [MaxFrames]float32
	var second []float32
	if m.Outputs() == 2 {
		second = right[:]
	}
	least := time.Hour
	for range 4 { // while others may use the processor
		gentle.Rest()
		start := time.Now()
		for range blocks {
			m.Process(left[:], second)
		}
		least = min(least, time.Since(start))
	}
	return least.Seconds() * Rate / (blocks * MaxFrames)
}

// Reset brings the model to rest, as after silence.
func (m *Model) Reset() {
	part := m.parts[m.active]
	part.network.reset()
	if m.in != nil {
		m.in.Settle(0)
		for i, v := range part.rest {
			m.out[i].Settle(v)
		}
	}
}

// Outputs is 1, or 2 for a model in stereo.
func (m *Model) Outputs() int { return m.parts[0].network.outputs() }

// Sizes is how many sizes the model plays in.
func (m *Model) Sizes() int { return len(m.parts) }

// SetSize chooses the size of a model that is slimmable, from 0 for the
// smallest to 1 for the largest. A size that comes in starts at rest.
func (m *Model) SetSize(value float64) {
	if i := m.Size(value); i != m.active {
		m.active = i
		m.Reset()
	}
}

// Size returns which of the Sizes SetSize would choose.
func (m *Model) Size(value float64) int {
	for i, part := range m.parts {
		if value < part.most {
			return i
		}
	}
	return len(m.parts) - 1
}

// Memory is what a size of the model goes through all the time. The weights may be
// those of other models too.
func (m *Model) Memory(size float64) [][]float32 { return m.parts[m.Size(size)].network.memory() }

// Follows reports whether the model can Follow another one.
func (m *Model) Follows() bool {
	for _, part := range m.parts {
		if !part.network.follow(nil) {
			return false
		}
	}
	return true
}

// Follow takes the state of another model of the same file.
func (m *Model) Follow(other *Model) {
	m.active, m.aims = other.active, other.aims
	copy(m.knobs, other.knobs)
	m.parts[m.active].network.follow(other.parts[m.active].network)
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
	const most, length = 64, 1024
	input, output, right := make([]float32, length), make([]float32, length), make([]float32, length)
	seed := uint32(1)
	for i := range input {
		seed = seed*1664525 + 1013904223
		input[i] = 0.05 * float32(int32(seed)) / (1 << 31)
	}
	copy(output, input)
	if m.Outputs() == 1 {
		right = nil
	}
	gentle.Rest()
	m.Process(output, right)
	m.Reset()
	var best float32
	sign = 1
	for d := range most {
		var sum float32
		for i := most; i < length; i++ {
			sum += (output[i] - m.Rest(0)) * input[i-d]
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

func known(value *float32) (float32, bool) {
	if value == nil {
		return 0, false
	}
	return *value, true
}
