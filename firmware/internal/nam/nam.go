// Package nam plays models of Neural Amp Modeler: the .nam files of versions
// 0.5 to 0.7, as NeuralAmpModelerCore reads them. It plays WaveNets (the A1
// and A2 models with every option of their files), LSTMs, ConvNets, Linear
// filters and slimmable containers of them, at 48 kHz.
package nam

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Rate is the only rate that models may be made for.
const Rate = 48000

// net is a network over blocks of frames.
type net interface {
	// run makes y, rows ys apart, of the frames of x, MaxFrames at most.
	run(x, y []float32, ys int)
	outputs() int
	// warmup is the frames of silence that bring it to rest.
	warmup() int
	// settle takes the state it is in, after the silence, as the state of rest.
	settle()
	// reset brings it to rest.
	reset()
}

// file is a .nam file.
type file struct {
	Version      string          `json:"version"`
	Architecture string          `json:"architecture"`
	Config       json.RawMessage `json:"config"`
	Weights      []float64       `json:"weights"`
	SampleRate   *float64        `json:"sample_rate"`
	Metadata     struct {
		Loudness    *float64 `json:"loudness"`
		InputLevel  *float64 `json:"input_level_dbu"`
		OutputLevel *float64 `json:"output_level_dbu"`
	} `json:"metadata"`
}

func parseFile(data []byte) (net, *file, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, nil, err
	}
	if err := version(f.Version); err != nil {
		return nil, nil, err
	}
	if r := f.SampleRate; r != nil && *r != Rate && *r != -1 {
		return nil, nil, fmt.Errorf("the model is made for %g Hz, and the pedal plays at %d Hz", *r, Rate)
	}
	w := make([]float32, len(f.Weights))
	for i, v := range f.Weights {
		w[i] = float32(v)
	}
	var n net
	var err error
	switch f.Architecture {
	case "WaveNet":
		n, err = newWaveNet(f.Config, w)
	case "LSTM":
		n, err = newLSTM(f.Config, w)
	case "ConvNet":
		n, err = newConvNet(f.Config, w)
	case "Linear":
		n, err = newLinear(f.Config, w)
	default:
		return nil, nil, fmt.Errorf("models of the architecture %q are not supported", f.Architecture)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", f.Architecture, err)
	}
	return n, &f, nil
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
	parts  []part // the sizes of a slimmable container, smallest first
	active int
	level  [2]float32 // dBu of full scale at the input and the output
	levels [2]bool
}

type part struct {
	net      net
	most     float64 // of the size that chooses it
	loudness float32
	loud     bool
	rest     float32
}

// Load reads a .nam file and brings the model to rest, as after silence.
func Load(data []byte) (*Model, error) {
	var head struct {
		Architecture string          `json:"architecture"`
		Version      string          `json:"version"`
		SampleRate   *float64        `json:"sample_rate"`
		Config       json.RawMessage `json:"config"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	m := &Model{}
	var top *file
	if head.Architecture == "SlimmableContainer" {
		if err := version(head.Version); err != nil {
			return nil, err
		}
		var c struct {
			Models []struct {
				MaxValue float64         `json:"max_value"`
				Model    json.RawMessage `json:"model"`
			} `json:"submodels"`
		}
		if err := json.Unmarshal(head.Config, &c); err != nil {
			return nil, err
		}
		if len(c.Models) == 0 {
			return nil, errors.New("a container without models")
		}
		for i, s := range c.Models {
			if i > 0 && s.MaxValue <= c.Models[i-1].MaxValue || i == len(c.Models)-1 && s.MaxValue < 1 {
				return nil, errors.New("the models of the container are out of order")
			}
			n, f, err := parseFile(s.Model)
			if err != nil {
				return nil, fmt.Errorf("model %d of the container: %w", i, err)
			}
			m.parts = append(m.parts, newPart(n, f, s.MaxValue))
		}
		top = &file{}
		if err := json.Unmarshal(data, top); err != nil {
			return nil, err
		}
		if r := top.SampleRate; r != nil && *r != Rate && *r != -1 {
			return nil, fmt.Errorf("the model is made for %g Hz, and the pedal plays at %d Hz", *r, Rate)
		}
	} else {
		n, f, err := parseFile(data)
		if err != nil {
			return nil, err
		}
		m.parts = []part{newPart(n, f, 1)}
		top = f
	}
	for i, p := range m.parts {
		if p.net.outputs() != 1 {
			return nil, errors.New("only models of one output channel are supported")
		}
		if !p.loud && top.Metadata.Loudness != nil {
			m.parts[i].loudness, m.parts[i].loud = float32(*top.Metadata.Loudness), true
		}
		m.parts[i].rest = warm(p.net)
	}
	for i, v := range []*float64{top.Metadata.InputLevel, top.Metadata.OutputLevel} {
		if v != nil {
			m.level[i], m.levels[i] = float32(*v), true
		}
	}
	m.active = len(m.parts) - 1
	return m, nil
}

func newPart(n net, f *file, most float64) part {
	p := part{net: n, most: most}
	if l := f.Metadata.Loudness; l != nil {
		p.loudness, p.loud = float32(*l), true
	}
	return p
}

// warm plays silence through a network, in blocks of 64 frames as the plugin
// does, until it is at rest, and returns what it plays then.
func warm(n net) float32 {
	var x [64]float32
	for done := 0; done < n.warmup(); done += len(x) {
		clear(x[:])
		n.run(x[:], x[:], 0)
	}
	n.settle()
	return x[len(x)-1]
}

// Process puts a block of frames through the model, in place.
func (m *Model) Process(x []float32) {
	n := m.parts[m.active].net
	for len(x) > 0 {
		b := x[:min(len(x), MaxFrames)]
		n.run(b, b, 0)
		x = x[len(b):]
	}
}

// Reset brings the model to rest, as after silence.
func (m *Model) Reset() { m.parts[m.active].net.reset() }

// Sizes is the number of sizes of a slimmable container, or 1.
func (m *Model) Sizes() int { return len(m.parts) }

// SetSize chooses the size of a slimmable container, from 0 for the
// smallest to 1 for the largest, as the Slim knob of the plugin does. A
// size that comes in starts at rest.
func (m *Model) SetSize(v float64) {
	i := len(m.parts) - 1
	for j, p := range m.parts {
		if v < p.most {
			i = j
			break
		}
	}
	if i != m.active {
		m.active = i
		m.parts[i].net.reset()
	}
}

// Loudness is how loud the model plays, in dB, if its file says. The models
// of a container may each say: then the one playing does.
func (m *Model) Loudness() (float32, bool) {
	p := m.parts[m.active]
	return p.loudness, p.loud
}

// Rest is what the model plays at rest: its biases make it other than 0.
func (m *Model) Rest() float32 { return m.parts[m.active].rest }

// InputLevel is the level in dBu of a full scale input when the model was
// made, if its file says.
func (m *Model) InputLevel() (float32, bool) { return m.level[0], m.levels[0] }

// OutputLevel is the level in dBu of a full scale output.
func (m *Model) OutputLevel() (float32, bool) { return m.level[1], m.levels[1] }
