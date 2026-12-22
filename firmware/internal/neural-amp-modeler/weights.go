package neural_amp_modeler

import (
	"errors"
	"fmt"
	"math"
)

// weights reads the weights of a network in the order that
// NeuralAmpModelerCore takes them.
type weights struct {
	w  []float32
	at int
}

func (r *weights) take(n int) []float32 {
	if n < 0 || n > most {
		panic(errTooBig)
	}
	if r.at+n > len(r.w) {
		panic(fmt.Sprintf("its %d weights are too few for its configuration", len(r.w)))
	}
	s := r.w[r.at : r.at+n]
	r.at += n
	return s
}

func (r *weights) check() error {
	if r.at != len(r.w) {
		return fmt.Errorf("the model has %d weights, which its configuration does not match", len(r.w))
	}
	return nil
}

// conv reads a convolution of k taps from in to out channels in groups, the
// oldest tap first, and returns its weight from input i to output o at tap
// t, which is 0 between groups.
func (r *weights) conv(out, in, k, groups int) (func(o, i, t int) float32, error) {
	if groups < 1 || in%groups != 0 || out%groups != 0 {
		return nil, fmt.Errorf("%d to %d channels do not go in %d groups", in, out, groups)
	}
	raw := r.take(out * in / groups * k)
	op, ip := out/groups, in/groups
	return func(o, i, t int) float32 {
		if i/ip != o/op {
			return 0
		}
		return raw[(o*ip+i%ip)*k+t]
	}, nil
}

func (r *weights) bias(n int, on bool) func(int) float32 {
	if !on {
		return nil
	}
	b := r.take(n)
	return func(i int) float32 { return b[i] }
}

// lift takes the lists of numbers named "weights" out of a file, nearly all of
// its bytes, which encoding/json would take long over. In their place it
// leaves which list it was.
func lift(data []byte) (rest []byte, lists [][]float32, err error) {
	const name = `"weights"`
	space := func(i int) int {
		for i < len(data) && (data[i] == ' ' || data[i] == '\n' || data[i] == '\r' || data[i] == '\t') {
			i++
		}
		return i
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
		j := space(i + 1)
		if j >= len(data) || data[j] != ':' {
			continue
		}
		if j = space(j + 1); j >= len(data) || data[j] != '[' {
			continue
		}
		rest = fmt.Append(append(rest, data[at:j]...), len(lists))
		list, n, err := numbers(data[j:])
		if err != nil {
			return nil, nil, err
		}
		lists = append(lists, list)
		at, i = j+n, j+n-1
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
			v, n := number(data[i:])
			if n == 0 {
				return nil, 0, fmt.Errorf("weight %d is no number", len(list))
			}
			list = append(list, v)
			i += n
		}
	}
	return nil, 0, errors.New("the weights do not end")
}

// number reads a number of JSON, n bytes long, or 0 when there is none.
func number(b []byte) (v float32, n int) {
	var digits uint64
	var power int
	i, minus := 0, false
	if len(b) > 0 && b[0] == '-' {
		minus = true
		i++
	}
	first, point := i, -1
	for ; i < len(b); i++ {
		if d := b[i] - '0'; d <= 9 {
			if digits < 1e18 {
				digits = digits*10 + uint64(d)
				if point >= 0 {
					power--
				}
			} else if point < 0 {
				power++
			}
		} else if b[i] == '.' && point < 0 {
			point = i
		} else {
			break
		}
	}
	if i == first {
		return 0, 0
	}
	if i < len(b) && b[i]|0x20 == 'e' {
		e, sign := 0, 1
		if i++; i < len(b) && (b[i] == '-' || b[i] == '+') {
			if b[i] == '-' {
				sign = -1
			}
			i++
		}
		for ; i < len(b) && b[i]-'0' <= 9; i++ {
			e = min(10*e+int(b[i]-'0'), 1000)
		}
		power += sign * e
	}
	x := float64(digits)
	switch {
	case digits == 0:
	case power >= 0:
		x *= math.Pow10(power)
	case power > -300:
		x /= math.Pow10(-power)
	default:
		x = 0
	}
	if minus {
		x = -x
	}
	return float32(x), i
}
