package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"fmt"
)

// proteusRate is the rate that the models of Proteus are trained at. Their
// files do not say.
const proteusRate = 44100

// numberList is an array of numbers, or of arrays of them, one after the other.
type numberList []float32

func (l *numberList) UnmarshalJSON(data []byte) (err error) {
	if string(data) != "null" {
		*l, _, err = numbers(data)
	}
	return err
}

// proteus reads a model of Proteus, NeuralPi or the trainer of AIDA-X: the
// state of a recurrent layer and a linear one of PyTorch. It may take one or
// two knobs of the amp beside the sound.
// https://github.com/GuitarML/Proteus/blob/main/src/RTNeuralLSTM.cpp
// https://github.com/Alec-Wright/CoreAudioML/blob/master/networks.py
func (l *loader) proteus(data []byte) (neuralNetwork, error) {
	var file struct {
		Model struct {
			Name    string      `json:"model"`
			Inputs  int         `json:"input_size"`
			Outputs int         `json:"output_size"`
			Hidden  int         `json:"hidden_size"`
			Layers  int         `json:"num_layers"`
			Unit    string      `json:"unit_type"`
			Skip    looseNumber `json:"skip"`
			Rate    looseNumber `json:"samplerate"`
		} `json:"model_data"`
		States map[string]numberList `json:"state_dict"`
	}
	file.Model.Name, file.Model.Outputs, file.Model.Layers, file.Model.Unit = "SimpleRNN", 1, 1, "LSTM"
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	model := file.Model
	if model.Name != "SimpleRNN" || model.Unit != "LSTM" && model.Unit != "GRU" {
		return nil, fmt.Errorf("a %s model of %s cells cannot play", model.Name, model.Unit)
	}
	skip := model.Skip.or(1)
	if model.Inputs < 1 || model.Inputs > 3 || model.Outputs != 1 || model.Hidden < 1 || model.Hidden > 4096 ||
		model.Layers < 1 || model.Layers > 64 || skip != 0 && skip != 1 {
		return nil, errors.New("a model of other inputs, outputs or cells than the pedal knows")
	}
	if err := l.setRate(model.Rate.or(proteusRate)); err != nil {
		return nil, err
	}
	hidden, inputs, gates := model.Hidden, model.Inputs, 4
	order := []int{0, 1, 2, 3}
	if model.Unit == "GRU" { // PyTorch has the reset before the update
		gates, order = 3, []int{1, 0, 2}
	}
	var broken error
	list := func(name string, size int) []float32 {
		all := file.States[name]
		if len(all) != size && broken == nil {
			broken = fmt.Errorf("%s has %d numbers, not %d", name, len(all), size)
		}
		return all
	}
	all := &sequence{input: make([]float32, hidden*MaxFrames), output: make([]float32, hidden*MaxFrames)}
	for i := range model.Layers {
		at := fmt.Sprintf("_l%d", i)
		input, state := list("rec.weight_ih"+at, gates*hidden*inputs), list("rec.weight_hh"+at, gates*hidden*hidden)
		inputBias, stateBias := list("rec.bias_ih"+at, gates*hidden), list("rec.bias_hh"+at, gates*hidden)
		cells := &recurrent{inputs: inputs, hidden: hidden, outputs: hidden, head: identity}
		if i == model.Layers-1 {
			head := list("lin.weight", hidden)
			cells.outputs, cells.head = 1, func(_, column, _ int) float32 { return head[column] }
			if bias := file.States["lin.bias"]; len(bias) > 0 {
				cells.headBias = func(int) float32 { return bias[0] }
			}
		}
		if broken != nil {
			return nil, broken
		}
		width, place := inputs, func(row int) int { return order[row/hidden]*hidden + row%hidden }
		cells.input = func(row, column int) float32 { return input[place(row)*width+column] }
		cells.state = func(row, column int) float32 { return state[place(row)*hidden+column] }
		for row := range gates * hidden {
			cells.bias = append(cells.bias, inputBias[place(row)])
			cells.stateBias = append(cells.stateBias, stateBias[place(row)])
		}
		create := newGatedRecurrentUnit
		if model.Unit == "LSTM" {
			for row, v := range cells.stateBias {
				cells.bias[row] += v
			}
			create = newLongShortTermMemory
		}
		network, err := create(cells)
		if err != nil {
			return nil, err
		}
		all.networks = append(all.networks, network)
		inputs = hidden
	}
	return &adjusted{neuralNetwork: all, in: 1, out: 1, skip: skip == 1}, nil
}

// olderWaveNet reads a model of SmartGuitarAmp, a WaveNet whose head takes the
// layers side by side, and makes the .nam one that is the same. What its input
// layer adds goes into the biases of the convolutions.
// https://github.com/GuitarML/SmartGuitarAmp/tree/main/src
func (l *loader) olderWaveNet(data []byte) (neuralNetwork, error) {
	var file struct {
		Activation string      `json:"activation"`
		Level      looseNumber `json:"level_adjust"`
		Inputs     int         `json:"input_channels"`
		Outputs    int         `json:"output_channels"`
		Channels   int         `json:"residual_channels"`
		Kernel     int         `json:"filter_width"`
		Dilations  []int       `json:"dilations"`
		Variables  []struct {
			Layer int        `json:"layer_idx"`
			Name  string     `json:"name"`
			Data  numberList `json:"data"`
		} `json:"variables"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	channels, kernel, layers := file.Channels, file.Kernel, len(file.Dilations)
	activation, known := map[string][2]string{
		"gated": {"exact tanh", "Sigmoid"}, "softgated": {"Softsign", "Softsign"}, "tanh": {"exact tanh"}, "relu": {"ReLU"},
		"sigmoid": {"Sigmoid"}, "softsign": {"Softsign"}, "linear": {"Identity"},
	}[file.Activation]
	if !known || file.Inputs != 1 || file.Outputs != 1 || channels < 1 || channels > 4096 || kernel < 1 || kernel > 4096 || layers == 0 {
		return nil, errors.New("an older WaveNet of a kind that cannot play")
	}
	rows, mode := channels, "none"
	if activation[1] != "" {
		rows, mode = 2*channels, "gated"
	}
	type key struct {
		layer int
		name  string
	}
	lists := map[key][]float32{}
	for _, variable := range file.Variables {
		lists[key{variable.Layer, variable.Name}] = variable.Data
	}
	var broken error
	list := func(layer int, name string, size int) []float32 {
		all := lists[key{layer, name}]
		if len(all) != size && broken == nil {
			broken = fmt.Errorf("%s of layer %d has %d numbers, not %d", name, layer, len(all), size)
		}
		return all
	}
	input, inputBias := list(-1, "W", channels), list(-1, "b", channels)
	head, headBias := list(layers, "W", layers*channels), list(layers, "b", 1)
	if broken != nil {
		return nil, broken
	}
	all := append([]float32{}, input...)
	for i := range layers {
		weight, bias := list(i, "W_conv", kernel*channels*rows), list(i, "b_conv", rows)
		out, outBias := list(i, "W_out", channels*channels), list(i, "b_out", channels)
		if broken != nil {
			return nil, broken
		}
		biases := make([]float32, rows)
		for row := range rows {
			biases[row] = bias[row]
			for channel := range channels {
				for tap := range kernel {
					v := weight[(tap*channels+channel)*rows+row]
					all = append(all, v)
					biases[row] += v * inputBias[channel]
				}
			}
		}
		all = append(all, biases...)
		all = append(all, make([]float32, rows)...) // from the condition
		for row := range channels {
			for channel := range channels {
				all = append(all, out[channel*channels+row])
			}
		}
		all = append(all, outBias...)
		all = append(append(all, head[i*channels:(i+1)*channels]...), 0) // its part of the head
	}
	all = append(all, 1, headBias[0], 1)
	if err := l.setRate(proteusRate); err != nil {
		return nil, err
	}
	configuration, err := json.Marshal(map[string]any{"layers": []any{map[string]any{
		"input_size": 1, "condition_size": 1, "channels": channels, "kernel_size": kernel, "dilations": file.Dilations,
		"activation": activation[0], "gating_mode": mode, "secondary_activation": activation[1],
		"head_size": 1, "head_bias": true, "head1x1": map[string]any{"active": true, "out_channels": 1},
	}}})
	if err != nil {
		return nil, err
	}
	parts, err := l.waveNet(configuration, all)
	if err != nil {
		return nil, err
	}
	gain := float32(file.Level.or(0))
	if gain == 0 {
		gain = 1
	}
	return &adjusted{neuralNetwork: parts[0].network, in: 1, out: gain}, nil
}
