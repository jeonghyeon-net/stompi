package neural_amp_modeler

import (
	"errors"
	"fmt"
	"math"
)

// weightReader reads the weights of a network in the order that
// NeuralAmpModelerCore takes them.
type weightReader struct {
	values []float32
	at     int
}

func (r *weightReader) take(count int) []float32 {
	if count < 0 || count > most {
		panic(errTooBig)
	}
	if r.at+count > len(r.values) {
		panic(fmt.Sprintf("its %d weights are too few for its configuration", len(r.values)))
	}
	some := r.values[r.at : r.at+count]
	r.at += count
	return some
}

func (r *weightReader) check() error {
	if r.at != len(r.values) {
		return fmt.Errorf("the model has %d weights, which its configuration does not match", len(r.values))
	}
	return nil
}

// convolution reads one of as many taps as the kernel from in to out channels in
// groups, the oldest tap first, and returns its weights, which are 0 between
// groups.
func (r *weightReader) convolution(out, in, kernel, groups int) (func(output, input, tap int) float32, error) {
	if groups < 1 || in%groups != 0 || out%groups != 0 {
		return nil, fmt.Errorf("%d to %d channels do not go in %d groups", in, out, groups)
	}
	raw := r.take(out * in / groups * kernel)
	outputs, inputs := out/groups, in/groups
	return func(output, input, tap int) float32 {
		if input/inputs != output/outputs {
			return 0
		}
		return raw[(output*inputs+input%inputs)*kernel+tap]
	}, nil
}

func (r *weightReader) bias(count int, on bool) func(int) float32 {
	if !on {
		return nil
	}
	biases := r.take(count)
	return func(index int) float32 { return biases[index] }
}

// lift takes the lists of numbers named "weights" out of a file, nearly all of
// its bytes, which encoding/json would take long over. In their place it
// leaves which list it was.
func lift(data []byte) (rest []byte, lists [][]float32, err error) {
	const name = `"weights"`
	space := func(index int) int {
		for index < len(data) && (data[index] == ' ' || data[index] == '\n' || data[index] == '\r' || data[index] == '\t') {
			index++
		}
		return index
	}
	at := 0 // from here on, it is yet to be copied
	for i := 0; i < len(data); i++ {
		if data[i] != '"' {
			continue
		}
		start := i
		for i++; i < len(data) && data[i] != '"'; i++ {
			if data[i] == '\\' {
				i++
			}
		}
		if i >= len(data) || string(data[start:i+1]) != name {
			continue
		}
		next := space(i + 1)
		if next >= len(data) || data[next] != ':' {
			continue
		}
		if next = space(next + 1); next >= len(data) || data[next] != '[' {
			continue
		}
		rest = fmt.Append(append(rest, data[at:next]...), len(lists))
		list, count, err := numbers(data[next:])
		if err != nil {
			return nil, nil, err
		}
		lists = append(lists, list)
		at, i = next+count, next+count-1
	}
	return append(rest, data[at:]...), lists, nil
}

// numbers reads an array of numbers, or of arrays of them, which may be in
// quotes, one after the other. It returns how many bytes it is long.
func numbers(data []byte) (list []float32, length int, err error) {
	list = []float32{}
	depth := 0
	for i := 0; i < len(data); {
		switch data[i] {
		case '[':
			depth++
			i++
		case ']':
			i++
			if depth--; depth == 0 {
				return list, i, nil
			}
		case ' ', '\n', '\r', '\t', ',', '"':
			i++
		default:
			v, length := number(data[i:])
			if length == 0 {
				return nil, 0, fmt.Errorf("weight %d is no number", len(list))
			}
			list = append(list, v)
			i += length
		}
	}
	return nil, 0, errors.New("the weights do not end")
}

// number reads a number of JSON and returns its length in bytes, or 0 when
// there is none.
func number(data []byte) (result float32, length int) {
	var digits uint64
	var power int
	index, minus := 0, false
	if len(data) > 0 && data[0] == '-' {
		minus = true
		index++
	}
	first, point := index, -1
	for ; index < len(data); index++ {
		if d := data[index] - '0'; d <= 9 {
			if digits < 1e18 {
				digits = digits*10 + uint64(d)
				if point >= 0 {
					power--
				}
			} else if point < 0 {
				power++
			}
		} else if data[index] == '.' && point < 0 {
			point = index
		} else {
			break
		}
	}
	if index == first {
		return 0, 0
	}
	if index < len(data) && data[index]|0x20 == 'e' {
		exponent, sign := 0, 1
		if index++; index < len(data) && (data[index] == '-' || data[index] == '+') {
			if data[index] == '-' {
				sign = -1
			}
			index++
		}
		for ; index < len(data) && data[index]-'0' <= 9; index++ {
			exponent = min(10*exponent+int(data[index]-'0'), 1000)
		}
		power += sign * exponent
	}
	value := float64(digits)
	switch {
	case digits == 0:
	case power >= 0:
		value *= math.Pow10(power)
	case power > -300:
		value /= math.Pow10(-power)
	default:
		value = 0
	}
	if minus {
		value = -value
	}
	return float32(value), index
}
