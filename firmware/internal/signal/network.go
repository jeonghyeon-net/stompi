package signal

// The pieces of a feedback delay network, after Signalsmith Audio's "Let's
// Write A Reverb" (MIT): https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/

// Householder reflects eight channels off their mean, which feeds each into
// every other without loss, for N adds and one multiply.
func Householder(x *[8]float32) {
	var sum float32
	for _, v := range x {
		sum += v
	}
	sum *= 2.0 / 8
	for i := range x {
		x[i] -= sum
	}
}

// Network is what eight lines feed each other through, a block at a time: a
// Hadamard matrix, and a damping filter for each.
type Network struct {
	bright, low [8]float32
	Gain, Lows  [8]float32 // of each line, and what its lows get more
	levels      [4]float32
	Damp, Split float32 // the low passes that take the highs, and find the lows
	Louder      float32 // what Level gains with each frame
	Level       float32 // of what comes out
}

// Mix takes what came out of the lines and turns it into what goes in, with
// the left side in the even ones and the right side in the odd ones. Then l
// and r have what came out.
func (w *Network) Mix(y *[8][32]float32, l, r []float32) {
	fours := len(l) / 4
	if fours > 0 {
		for i := range w.levels {
			w.levels[i] = w.Level + float32(i)*w.Louder
		}
		mix(w, y, &l[0], &r[0], fours)
	}
	w.mix(y, l, r, 4*fours)
}

// mix does what Mix does, from a frame on.
func (w *Network) mix(y *[8][32]float32, l, r []float32, from int) {
	for i := from; i < len(l); i++ {
		var x [8]float32
		for c := range x {
			x[c] = y[c][i]
		}
		in := [2]float32{l[i], r[i]}
		level := w.Level + float32(i)*w.Louder
		l[i], r[i] = level*(x[0]-x[2]+x[4]-x[6]), level*(x[1]-x[3]+x[5]-x[7])
		for apart := 1; apart < 8; apart *= 2 {
			for c := range x {
				if c&apart == 0 {
					x[c], x[c+apart] = x[c]+x[c+apart], x[c]-x[c+apart]
				}
			}
		}
		for c, v := range x {
			w.bright[c] += w.Damp * (v - w.bright[c])
			w.low[c] += w.Split * (w.bright[c] - w.low[c])
			y[c][i] = w.Gain[c]*w.bright[c] + w.Lows[c]*w.low[c] + in[c&1]
		}
	}
}

// mix is in network_arm64.s.
//
//go:noescape
func mix(network *Network, y *[8][32]float32, l, r *float32, fours int)

// Line delays by a whole number of frames, which may change only while it is
// silent.
type Line struct {
	buf, store []float32
	at         int
}

// NewLine makes a line that may delay by up to most frames.
func NewLine(most int) *Line {
	s := make([]float32, max(most, 1))
	return &Line{buf: s, store: s}
}

// SetLength sets the delay and forgets the past.
func (l *Line) SetLength(frames int) {
	l.Clear()
	l.buf, l.at = l.store[:min(max(frames, 1), len(l.store))], 0
}

// Clear forgets the past.
func (l *Line) Clear() { clear(l.store) }

// Process puts a frame in and returns the one from the length ago.
func (l *Line) Process(x float32) float32 {
	y := l.buf[l.at]
	l.buf[l.at] = x
	l.at++
	if l.at == len(l.buf) {
		l.at = 0
	}
	return y
}
