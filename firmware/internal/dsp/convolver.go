package dsp

// Convolver runs a sound through an impulse response, such as of a cabinet,
// with no delay: uniformly partitioned overlap-save with the spectra of the
// past partitions in a delay line (Wefers and Vorländer, "Optimal filter
// partitions for real-time FIR filtering", DAFx-11). Process takes any
// number of frames, and a frame comes out as soon as it goes in.
type Convolver struct {
	size, parts int // frames in a partition, and partitions in the response
	fft         *FFT
	filter      []float32 // the spectra of the partitions of the response, the last first
	past        []float32 // the spectra of the last partitions of the input, twice over
	at          int       // where in past the newest is
	sum         []float32 // what the partitions before make of the one coming in
	spectrum    []float32
	in          []float32 // the last partition and the one coming in
	out         []float32
	fill        int // frames in the one coming in
}

// NewConvolver makes a convolver with partitions of block frames, a power of
// two from 32 to 16384. Each Process costs about the same when it takes a
// block.
func NewConvolver(ir []float32, block int) *Convolver {
	n := 2 * block
	parts := max(1, (len(ir)+block-1)/block)
	c := &Convolver{size: block, parts: parts, fft: NewFFT(n),
		filter: make([]float32, parts*n), past: make([]float32, 2*parts*n),
		sum: make([]float32, n), spectrum: make([]float32, n), in: make([]float32, n), out: make([]float32, n)}
	frame := make([]float32, n)
	for p := range parts {
		clear(frame)
		for i, v := range ir[min(len(ir), p*block):min(len(ir), (p+1)*block)] {
			frame[i] = v / float32(n) // the inverse FFT makes it n times as loud
		}
		c.fft.Forward(c.filter[(parts-1-p)*n:], frame)
	}
	return c
}

// Process convolves x in place.
func (c *Convolver) Process(x []float32) {
	n := 2 * c.size
	for len(x) > 0 {
		m := min(len(x), c.size-c.fill)
		chunk := x[:m]
		x = x[m:]
		// the partition coming in, filled in so far, against the first of
		// the response, and the rest from before
		copy(c.in[c.size+c.fill:], chunk)
		c.fft.Forward(c.spectrum, c.in)
		copy(c.out, c.sum)
		multiply(c.out, c.spectrum, c.filter[(c.parts-1)*n:], 1)
		c.fft.Inverse(c.out, c.out)
		copy(chunk, c.out[c.size+c.fill:])
		if c.fill += m; c.fill == c.size {
			c.next()
		}
	}
}

// next keeps the partition that has come in and works out what it and those
// before make of the next.
func (c *Convolver) next() {
	n := 2 * c.size
	c.at = (c.at + 1) % c.parts
	copy(c.past[c.at*n:], c.spectrum)
	copy(c.past[(c.at+c.parts)*n:], c.spectrum)
	clear(c.sum)
	if c.parts > 1 {
		// past holds every spectrum twice, so that the newest parts-1 are
		// in a row, oldest first, as the filter is
		multiply(c.sum, c.past[(c.at+2)*n:], c.filter, c.parts-1)
	}
	copy(c.in, c.in[c.size:])
	clear(c.in[c.size:])
	c.fill = 0
}

// multiply adds to acc the products, bin by bin, of parts spectra in x and
// in h, one after another.
func multiply(acc, x, h []float32, parts int) {
	n := len(acc)
	// bin 0 holds two real bins, which multiplyAdd takes for a complex one
	low, top := acc[0], acc[4]
	for p := range parts {
		low += x[p*n] * h[p*n]
		top += x[p*n+4] * h[p*n+4]
	}
	multiplyAdd(acc, x[:parts*n], h[:parts*n], parts)
	acc[0], acc[4] = low, top
}

// multiplyAdd adds to acc the complex products of parts spectra in x and in
// h, in the order of FFT, sixteen bins at a time.
//
//go:noescape
func multiplyAdd(acc, x, h []float32, parts int)
