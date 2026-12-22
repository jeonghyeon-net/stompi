package effect

func init() {
	register(&Kind{Name: "stereo", Title: "Stereo Tool", Group: "utility",
		About: "Balance, width and which side goes where",
		New:   func() Block { return wide(&stereo{}) },
		Params: []Param{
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

func (s *stereo) ProcessStereo(l, r, p []float32, _ *Context) {
	m := sources[choice(p[2], len(sources))]
	left, right := min(1-p[0]/100, 1), min(1+p[0]/100, 1)
	if choice(p[3], 2) == 1 {
		right = -right
	}
	same, cross := 0.5+p[1]/200, 0.5-p[1]/200
	to := [4]float32{
		left * (same*m[0] + cross*m[2]), left * (same*m[1] + cross*m[3]),
		right * (cross*m[0] + same*m[2]), right * (cross*m[1] + same*m[3]),
	}
	for i := range l {
		a, b := l[i], r[i]
		l[i] = s.mix[0].next(to[0])*a + s.mix[1].next(to[1])*b
		r[i] = s.mix[2].next(to[2])*a + s.mix[3].next(to[3])*b
	}
}
