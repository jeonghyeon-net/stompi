package signal

// Lags is how many places Correlate looks at.
const Lags = 16

// Correlate compares a sound with stretches of the past that start at each of
// its first frames: products has the sums of the products with each, squares
// those of the squares in each. The past goes on by step frames for each of
// the sound.
func Correlate(products, squares *[Lags]float32, sound, past []float32, step int) {
	_ = past[(len(sound)-1)*step+Lags-1]
	correlate(products, squares, &sound[0], &past[0], len(sound), step)
}

// Differ returns the sum of the squares of the differences between two sounds,
// over whole fours of frames.
func Differ(first, second []float32) float32 {
	second = second[:len(first)]
	return differ(&first[0], &second[0], len(first)/4)
}

// Dot returns the sum of the products of two sounds, over whole fours of frames.
func Dot(first, second []float32) float32 {
	second = second[:len(first)]
	return dot(&first[0], &second[0], len(first)&^3)
}

// These are in alike_arm64.s.

//go:noescape
func correlate(products, squares *[Lags]float32, sound, past *float32, frames, step int)

//go:noescape
func differ(first, second *float32, fours int) float32
