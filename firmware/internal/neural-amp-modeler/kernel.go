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

// multiplyTile does a product over a tile: each frame of the output, outputStep
// numbers from the one before, is biases + weights·input, plus that of carry when
// it is not nil. The input comes in runs, which start at numbers[at] and are as
// shape says. For eight rows of the output at a time, or the last four or fewer,
// weights has those of each input in turn. ahead is the runs of
// the product after this one, which it fetches into the cache. It may write four
// rows where there are fewer.
//
// When sum is not nil, it does a whole layer of eight rows or fewer without
// leaving the registers: the product goes through a leaky ReLU, as max(x, slope·x)
// for slopes from 0 to 1, or fastTanh, and is added to sum. The output, when it is not
// nil, is a product of that, with the biases and weights that follow, plus carry.
//
//go:noescape
func multiplyTile(output *float32, outputStep int, carry *float32, carryStep int, numbers *float32, at, ahead *int32, shape *run, runs int, weights, biases *float32, rows int, sum *float32, constants *constants, tanh bool)

// dots is multiplyTile for one row of output, whose weights are those of each
// input in turn, up to a multiple of four in each run.
//
//go:noescape
func dots(output *float32, outputStep int, numbers *float32, at *int32, shape *run, runs int, weights, biases *float32)

// activate applies the same leaky ReLU or fastTanh to so many numbers, a multiple
// of 8, and adds them to those of sum when it is not nil.
//
//go:noescape
func activate(frames, sum *float32, count int, constants *constants, tanh bool)

// gates puts weights·input in the output, of a multiple of 16 rows. The weights go
// sixteen rows at a time, column by column.
//
//go:noescape
func gates(output, weights, input *float32, rows, columns int)

// cells moves so many cells of an LSTM on, a multiple of 4: gates holds their
// input, forget, candidate and output gates before the activations, as many of
// each, those of the sigmoids halved.
//
//go:noescape
func cells(gates, kept, output *float32, count int, constants *constants)
