package effect

// The echoes of a delay or a reverb that goes off ring on. It is at rest when it has
// been silent for longer than any of them pause, or fades out when it never ends. Its
// knobs wait until it is on again, since a scene may have others for it.
const (
	faint   = 1e-5
	resting = 10 * Rate
	endless = 30 * Rate
	sinking = Rate // that fade
)

// remains is what still sounds of a block that is off.
type remains struct {
	rings       bool
	level       float32
	quiet, long int // frames without a sound, and since the block went off
}

// ringsOn reports whether what the blocks of a kind made still sounds when they are off.
func (k *Kind) ringsOn() bool { return k.Group == "delay" || k.Group == "reverb" }

// ring fades what goes into the block, and not what comes out, so that the guitar is
// there all the time.
func (s *Slot) ring(left, right []float32, target float32, stereo bool, context *Context) {
	dryL, dryR := s.dry[0][:len(left)], s.dry[1][:len(left)]
	from := s.level
	for i := range left {
		s.level = towards(s.level, target, 1.0/fade)
		g := curve(s.level)
		left[i] *= g
		right[i] *= g
	}
	s.context = *context // of its own, as other cores read that of the chain
	s.context.Off = target == 0
	s.play(left, right, stereo, &s.context)
	tail := &s.tail
	if tail.rings = true; target == 1 {
		tail.quiet, tail.long = 0, 0
	}
	open, step := tail.fades(s.cut.Load() || s.away)
	last := s.last.Load()
	var peak float32
	for i := range left {
		from = towards(from, target, 1.0/fade)
		tail.level = towards(tail.level, open, step)
		wet, dry := curve(tail.level), 1-curve(from)
		if last {
			dry = 0
		}
		if peak = max(peak, left[i], -left[i]); stereo {
			peak = max(peak, right[i], -right[i])
		}
		left[i] = wet*left[i] + dry*dryL[i]
		right[i] = wet*right[i] + dry*dryR[i]
	}
	if s.level > 0 {
		return
	}
	tail.lasts(peak, len(left))
}

// fades returns where the level goes, and by how much for each frame.
func (r *remains) fades(end bool) (level, step float32) {
	if end {
		return 0, 1.0 / fade
	}
	if r.long > endless {
		return 0, 1.0 / sinking
	}
	return 1, 1.0 / fade
}

// lasts counts frames with a peak, and ends once there is nothing more to hear.
func (r *remains) lasts(peak float32, frames int) {
	r.long += frames
	if r.quiet += frames; peak > faint {
		r.quiet = 0
	}
	if r.quiet > resting || r.level == 0 {
		r.rings = false
	}
}
