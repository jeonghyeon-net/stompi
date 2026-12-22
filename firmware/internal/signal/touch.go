package signal

// Touch reads x, so that it is in the caches of the core. What it returns only
// keeps the compiler from leaving that out.
func Touch(x []float32) (sum float32) {
	const line = 16 // numbers in a line of the cache
	for i := 0; i < len(x); i += line {
		sum += x[i]
	}
	return sum
}
