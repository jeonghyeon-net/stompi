package signal

// Touch reads samples, so that it is in the caches of the core. What it returns only
// keeps the compiler from leaving that out.
func Touch(samples []float32) (sum float32) {
	const line = 16 // numbers in a line of the cache
	for i := 0; i < len(samples); i += line {
		sum += samples[i]
	}
	return sum
}
