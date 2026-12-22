package signal

// The pieces of a feedback delay network, after Signalsmith Audio's "Let's
// Write A Reverb" (MIT): https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/

// Householder reflects eight channels off their mean, which feeds each into
// every other without loss, for N adds and one multiply.
func Householder(channels *[8]float32) {
	var sum float32
	for _, v := range channels {
		sum += v
	}
	sum *= 2.0 / 8
	for i := range channels {
		channels[i] -= sum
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
// the left side in the even ones and the right side in the odd ones. Then left
// and right have what came out.
func (w *Network) Mix(lines *[8][32]float32, left, right []float32) {
	fours := len(left) / 4
	if fours > 0 {
		for i := range w.levels {
			w.levels[i] = w.Level + float32(i)*w.Louder
		}
		mix(w, lines, &left[0], &right[0], fours)
	}
	w.mix(lines, left, right, 4*fours)
}

// mix does what Mix does, from a frame on.
func (w *Network) mix(lines *[8][32]float32, left, right []float32, from int) {
	for i := from; i < len(left); i++ {
		var channels [8]float32
		for c := range channels {
			channels[c] = lines[c][i]
		}
		in := [2]float32{left[i], right[i]}
		level := w.Level + float32(i)*w.Louder
		left[i], right[i] = level*(channels[0]-channels[2]+channels[4]-channels[6]), level*(channels[1]-channels[3]+channels[5]-channels[7])
		for apart := 1; apart < 8; apart *= 2 {
			for c := range channels {
				if c&apart == 0 {
					channels[c], channels[c+apart] = channels[c]+channels[c+apart], channels[c]-channels[c+apart]
				}
			}
		}
		for c, v := range channels {
			w.bright[c] += w.Damp * (v - w.bright[c])
			w.low[c] += w.Split * (w.bright[c] - w.low[c])
			lines[c][i] = w.Gain[c]*w.bright[c] + w.Lows[c]*w.low[c] + in[c&1]
		}
	}
}

// mix is in network_arm64.s.
//
//go:noescape
func mix(network *Network, lines *[8][32]float32, left, right *float32, fours int)

// Line delays by a whole number of frames, which may change only while it is
// silent.
type Line struct {
	buffer, store []float32
	at            int
}

// NewLine makes a line that may delay by up to most frames.
func NewLine(most int) *Line {
	frames := make([]float32, max(most, 1))
	return &Line{buffer: frames, store: frames}
}

// SetLength sets the delay and forgets the past.
func (l *Line) SetLength(frames int) {
	l.Clear()
	l.buffer, l.at = l.store[:min(max(frames, 1), len(l.store))], 0
}

// Clear forgets the past.
func (l *Line) Clear() { clear(l.store) }

// Process puts a frame in and returns the one from the length ago.
func (l *Line) Process(sample float32) float32 {
	output := l.buffer[l.at]
	l.buffer[l.at] = sample
	l.at++
	if l.at == len(l.buffer) {
		l.at = 0
	}
	return output
}
