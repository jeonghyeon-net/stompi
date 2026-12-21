package nam

import "fmt"

// weights reads the weights of a network in the order that
// NeuralAmpModelerCore takes them.
type weights struct {
	w  []float32
	at int
}

func (r *weights) take(n int) []float32 {
	if r.at+n > len(r.w) {
		r.at = len(r.w) + 1
		return make([]float32, n)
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
