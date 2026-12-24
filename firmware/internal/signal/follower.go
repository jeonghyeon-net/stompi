package signal

import "math"

// Follower hears the pitch of single notes, from 30 to 1500 Hz. For every
// period that a note may have it keeps how alike the sound is to itself a period
// ago, as YIN and McLeod's method do, but all the time and only for what came after
// the last pick. So the first period that repeats tells the note: some 6 ms after
// one period of it.
//
// How often a period was seen to repeat, times the logarithm of how well, is
// what speaks for it. A longer one was seen less, so of a period and its
// multiples the shortest wins, and nothing is said before enough speaks.
type Follower struct {
	low                            [2]StateVariable
	past                           [2 * followerPast]float32 // the latest first, twice
	at, count                      int
	products, squares, keep, alike [followerPeriods]float32
	since                          int // the last pick
	level, most, loudest           float32
	heard, calm, candidate         float32 // periods
	sure                           float32
	agreed, doubted                int
}

const (
	followerEvery   = 8 // frames to one of the slowed sound
	followerRate    = Rate / followerEvery
	followerPast    = 256
	followerPeriods = 212
	followerLongest = 206
	followerSeen    = 100 // of how many frames that repeat speak
	followerEnough  = 25
	followerLow     = 48 // the period of a string so low, 125 Hz
)

// NewFollower makes a follower.
func NewFollower() *Follower {
	follower := &Follower{calm: followerRate}
	follower.low[0].Tune(2000, 0.541)
	follower.low[1].Tune(2000, 1.307)
	for period := range follower.keep {
		follower.keep[period] = float32(math.Exp(-1 / max(0.5*float64(period), 24)))
	}
	return follower
}

// Process hears a block and returns the pitch of its last note, and how sure it is
// from 0, when nothing is heard or a new note not yet known, to 1. Until it is known
// the pitch is that of the note before.
func (f *Follower) Process(samples []float32) (hertz, sure float32) {
	for _, sample := range samples {
		sample, _, _ = f.low[0].Process(sample)
		sample, _, _ = f.low[1].Process(sample)
		if f.count++; f.count == followerEvery {
			f.count = 0
			f.hear(sample)
		}
	}
	return followerRate / f.calm, f.sure
}

func (f *Follower) hear(sample float32) {
	if !(sample*sample < 1e4) { // a fault, also not a number
		f.low[0].Reset()
		f.low[1].Reset()
		sample = 0
	}
	f.level += 0.2 * (sample*sample - f.level)
	f.loudest = max(0.99997*f.loudest, f.level)
	if f.most *= 0.996; f.level > 2*f.most {
		f.since = 0
		clear(f.products[:])
		clear(f.squares[:])
		clear(f.alike[:])
	}
	f.most = max(f.most, f.level, 1e-9)
	f.at = (f.at + followerPast - 1) % followerPast
	f.past[f.at], f.past[f.at+followerPast] = sample, sample
	if f.since++; f.since > 8 {
		agree(&f.products[0], &f.squares[0], &f.keep[0], &f.alike[0], &f.past[f.at], min(f.since, followerPeriods)/4)
	}
	if f.at%4 > 0 {
		return
	}
	best, most, same, still := f.weigh()
	switch {
	case still > 0 && 1.6*still >= most:
		f.heard, f.doubted = same, 0
	case most < followerEnough:
		f.heard, f.agreed = 0, 0
	default:
		f.doubted++
		if f.agreed++; !closeTo(best, f.candidate, 0.015) {
			f.agreed = 0
		}
		f.candidate = best
		if f.agreed >= 2 && (f.heard == 0 || f.since < 180 || f.doubted > 15) {
			f.heard, f.doubted = best, 0
		}
	}
	if f.sure = 0; f.heard == 0 {
		return
	}
	part := f.top(int(f.heard + 0.5))
	f.sure = min(f.between(int(f.heard+0.5), part), 1)
	period := f.exact(f.heard)
	if !closeTo(period, f.calm, 0.03) {
		f.calm = period
	}
	f.calm += 0.36 * (period - f.calm)
}

// weigh returns the period for which most speaks, and the one heard so far.
func (f *Follower) weigh() (best, most, same, still float32) {
	if f.most < 1e-7 || f.heard == 0 && f.most < max(1e-4*f.loudest, 1e-6) {
		return 0, 0, 0, 0
	}
	alike := f.alike[:max(min(f.since-2, followerLongest), 5)]
	for period, last := 3, len(alike)-1; period < last; period++ {
		for period < last && alike[period+1] < alike[period] {
			period++
		}
		for period < last && alike[period+1] >= alike[period] {
			period++
		}
		if period == last || alike[period] < 0.5 {
			continue
		}
		part := f.top(period)
		speaks := -float32(min(f.since-period, followerSeen)) * (math.Ln2*Log2(max(1-f.between(period, part), 0)+0.2) + 0.2*Log2(float32(period)/8))
		at := float32(period) + part
		if closeTo(at, f.heard, 0.06) {
			same, still = at, speaks
		}
		if speaks > most && f.since-period >= 18 {
			best, most = at, speaks
		}
	}
	if whole := f.whole(best); whole > 0 {
		best = whole
	}
	if still > 0 && f.whole(same) > 0 {
		still = 0
	}
	if closeTo(best, f.heard, 0.06) {
		same, still = best, most
	}
	return best, most, same, still
}

// whole returns the period of which another is only a half or a third, or 0. The second
// or third partial of a low string may be by far the loudest: its period repeats well,
// but the whole one five times better.
func (f *Follower) whole(period float32) float32 {
	nearest := int(period + 0.5)
	if nearest < 4 {
		return 0
	}
	rest := 1 - f.between(nearest, period-float32(nearest))
	for count := float32(2); count < 4; count++ {
		from, to := int(count*period*0.96), int(count*period*1.04)+2
		if to >= min(f.since-18, followerLongest) {
			return 0
		}
		if from < followerLow {
			continue
		}
		at := from + highest(f.alike[from:to])
		if f.alike[at] < 0.98 || f.alike[at] < max(f.alike[at-1], f.alike[at+1]) {
			continue
		}
		if part := f.top(at); rest+0.003 > 5*(1.003-f.between(at, part)) {
			return float32(at) + part
		}
	}
	return 0
}

// exact measures a period over as many as last 10 ms.
func (f *Follower) exact(period float32) float32 {
	alike := &f.alike
	for count := int(60 / period); count > 1; count-- {
		at := int(float32(count)*period + 0.5)
		if at > f.since-18 {
			continue
		}
		if alike[at-1] > alike[at] {
			at--
		} else if alike[at+1] > alike[at] {
			at++
		}
		if alike[at] >= max(alike[at-1], alike[at+1], 0.9*alike[int(period+0.5)]) {
			return (float32(at) + f.top(at)) / float32(count)
		}
	}
	return period
}

// top returns how far from a period the top next to it lies, on a sine through three points.
func (f *Follower) top(period int) float32 {
	before, middle, after := f.alike[period-1], f.alike[period], f.alike[period+1]
	part := 1 - max(before+after, 0)/(2*middle) // 1 less the cosine of a turn of the sine from a point to the next
	if part <= 0 {
		return 0
	}
	turn := float32(math.Sqrt(float64(2*part))) * (1 + part*(1.0/12+part*3/160))
	slope := (after - before) / (2 * middle * float32(math.Sqrt(float64(part*(2-part)))))
	return min(max(slope/((1+0.28*slope*slope)*turn), -0.5), 0.5)
}

// between returns how alike the sound is to itself between two periods, by a curve through six.
func (f *Follower) between(period int, part float32) float32 {
	if part < 0 {
		period, part = period-1, part+1
	}
	return max(curve(f.alike[period-2:period+4], part), f.alike[period])
}

// curve goes through six points; part is from 0 at the third to 1 at the fourth.
func curve(points []float32, part float32) float32 {
	a, b, c, d, e := part+2, part+1, part-1, part-2, part-3
	near, far := a*b*part, c*d*e
	return part*far*(a*points[1]/24-b*points[0]/120) + a*b*d*e*(part*points[3]-c*points[2])/12 + near*c*(d*points[5]/120-e*points[4]/24)
}

// closeTo reports whether two periods are the same but for a part.
func closeTo(one, other, part float32) bool {
	return max(one-other, other-one) < part*other
}

// agree adds the latest frame to what is known of each period, over fours of them.
//
//go:noescape
func agree(products, squares, keep, alike, past *float32, fours int)
