package effect

func init() {
	register(&Kind{Name: "stereo", Title: "Stereo Tool", Group: "utility",
		About: "Balance, width and which side goes where",
		New:   func() Block { return wide(&stereo{}) },
		Parameters: []Parameter{
			{Name: "balance", Title: "Balance", Unit: "%", Min: -100, Max: 100},
			{Name: "width", Title: "Width", Unit: "%", Min: 0, Max: 200, Default: 100},
			switchKnob("source", "Source", 0, "stereo", "mono", "left", "right", "swapped"),
			switchKnob("flip", "Right phase", 0, "normal", "inverted"),
		}})
}

// sources are the choices of source: what of the left and the right goes to
// the left, and what to the right.
var sources = [5][4]float32{{1, 0, 0, 1}, {0.5, 0.5, 0.5, 0.5}, {1, 0, 1, 0}, {0, 1, 0, 1}, {0, 1, 1, 0}}

// stereo sets where the two sides go. All its knobs make one matrix, which
// glides.
type stereo struct{ mix [4]ease }

// works says that a width and a source need sides that differ.
func (*stereo) works(knob int, stereo bool, knobs func(int) float32) bool {
	source := choice(knobs(2), len(sources))
	return knob != 1 && knob != 2 || stereo && (knob == 2 || source == 0 || source == 4)
}

func (s *stereo) ProcessStereo(left, right, knobs []float32, _ *Context) {
	matrix := sources[choice(knobs[2], len(sources))]
	wetLeft, wetRight := min(1-knobs[0]/100, 1), min(1+knobs[0]/100, 1)
	if choice(knobs[3], 2) == 1 {
		wetRight = -wetRight
	}
	same, cross := 0.5+knobs[1]/200, 0.5-knobs[1]/200
	to := [4]float32{
		wetLeft * (same*matrix[0] + cross*matrix[2]), wetLeft * (same*matrix[1] + cross*matrix[3]),
		wetRight * (cross*matrix[0] + same*matrix[2]), wetRight * (cross*matrix[1] + same*matrix[3]),
	}
	for i := range left {
		a, b := left[i], right[i]
		left[i] = s.mix[0].next(to[0])*a + s.mix[1].next(to[1])*b
		right[i] = s.mix[2].next(to[2])*a + s.mix[3].next(to[3])*b
	}
}
