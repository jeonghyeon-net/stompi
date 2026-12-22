package signal

import "math/bits"

// Octaves are narrow bands of a sound, each a wave of its own size and phase,
// which play at half and at twice their phase:
// E. Thuillier, "Real-Time Polyphonic Octave Doubling for the Guitar" (2016).
type Octaves []bands

// bands are four neighbours.
type bands struct {
	pole, gain [2][4]float32 // of a complex resonator, twice over
	//nolint:unused // the first and the slow are for the kernel alone
	first, second [2][4]float32 // its state: the second is the band
	//nolint:unused
	level, slow [4]float32 // its size now, and rising no faster than the attack
	side        [4]float32 // 1 or -1: on which side of the circle its half phase is
	before, was [4]float32 // the level and the imaginary part a frame ago
	half        [4]float32 // the band at half its phase, but for the side
	crossed     uint32     // a bit for each whose phase came past half a turn
	_           [3]uint32
}

// Add appends a band.
func (o *Octaves) Add(index int, pole, gain [2]float32) {
	if index%4 == 0 {
		*o = append(*o, bands{side: [4]float32{1, 1, 1, 1}})
	}
	four := &(*o)[index/4]
	for part := range pole {
		four.pole[part][index%4], four.gain[part][index%4] = pole[part], gain[part]
	}
}

// Next takes a frame and returns an octave down and one up. The bands grow
// louder by a part rise of the way.
func (o Octaves) Next(sample, rise float32) (down, up float32) {
	down, up = octave(&o[0], len(o), sample, rise)
	for i := range o {
		for left := o[i].crossed; left != 0; left &= left - 1 {
			j := bits.TrailingZeros32(left)
			if o.turn(4*i + j) {
				down += 2 * o[i].side[j] * o[i].half[j]
			}
		}
	}
	return down, up
}

// turn puts a band whose half phase is past a quarter turn, where it is silent,
// on the side where it agrees with a louder neighbour, or on the other one if
// there is none. It reports whether that is a new side.
func (o Octaves) turn(index int) bool {
	four, place := &o[index/4], index%4
	side := -four.side[place]
	most, near := four.level[place], float32(0)
	if index > 0 {
		if beside := &o[(index-1)/4]; beside.level[(index-1)%4] > most {
			most, near = beside.level[(index-1)%4], beside.side[(index-1)%4]*beside.second[1][(index-1)%4]
		}
	}
	// the next one has not had its turn, so it counts as it was
	if index+1 < 4*len(o) {
		if beside := &o[(index+1)/4]; beside.before[(index+1)%4] > most {
			near = beside.side[(index+1)%4] * beside.was[(index+1)%4]
		}
	}
	if near != 0 && (near < 0) != (side*four.second[1][place] < 0) {
		side = -side
	}
	turned := side != four.side[place]
	four.side[place] = side
	return turned
}

// octave is in octave_arm64.s.
//
//go:noescape
func octave(fours *bands, count int, sample, rise float32) (down, up float32)
