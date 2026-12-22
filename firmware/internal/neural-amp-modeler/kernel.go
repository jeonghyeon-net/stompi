package neural_amp_modeler

// tile is the frames that the kernels take at a time: a block is rounded up
// to it, into room that the next block writes over.
const tile = 16

// constants holds the slope of a leaky ReLU and the constants of fastTanh,
// for the kernels that apply them.
type constants [8]float32

func newConstants(slope float32) *constants {
	return &constants{slope, 2.45550750702956, 0.893229853513558, 0.821226666969744, 2.44506634652299, 0.814642734961073}
}

var tanhConstants = newConstants(0)

// gemm does a product over a tile: frame t of y, ys rows from the one before,
// is b + W·x, plus that of c when it is not nil. x comes in runs, which start
// at f[at] and are as shape says. For eight rows of y at a time, or the last
// four or fewer, w has the weights of each input in turn. ahead is the runs of
// the product after this one, which it fetches into the cache. It may write four
// rows where there are fewer.
//
// When sum is not nil, it does a whole layer of eight rows or fewer without
// leaving the registers: the product goes through a leaky ReLU and is added to
// sum, and y, when it is not nil, is a product of that, with the biases and
// weights that follow in w, plus c.
//
//go:noescape
func gemm(y *float32, ys int, c *float32, cs int, f *float32, at, ahead *int32, shape *run, runs int, w, b *float32, rows int, sum *float32, slope float32)

// dots is gemm for one row of y, whose weights are those of each input in turn,
// up to a multiple of four in each run.
//
//go:noescape
func dots(y *float32, ys int, f *float32, at *int32, shape *run, runs int, w, b *float32)

// activate applies a leaky ReLU, as max(x, slope·x) for slopes from 0 to 1, or
// fastTanh to n numbers of z, a multiple of 8, and adds them to those of s when
// it is not nil.
//
//go:noescape
func activate(z, s *float32, n int, k *constants, tanh bool)

// gates puts w·x in y, rows a multiple of 16. The weights go sixteen rows at a
// time, column by column.
//
//go:noescape
func gates(y, w, x *float32, rows, columns int)

// cells moves n cells of an LSTM on, a multiple of 4: y holds their input,
// forget, candidate and output gates before the activations, n of each, those
// of the sigmoids halved.
//
//go:noescape
func cells(y, c, h *float32, n int, k *constants)
