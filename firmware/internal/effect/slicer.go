package effect

func init() {
	register(&Kind{Name: "slicer", Title: "Slicer", Group: "modulation",
		About: "Chops the sound into a rhythm",
		New:   func() Block { return wide(&slicer{lfo: newLFO(8)}) },
		Params: []Param{
			{Name: "rate", Title: "Steps", Unit: "Hz", Min: 1, Max: 25, Default: 8, Log: true},
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 11},
			switchKnob("pattern", "Pattern", 0, "every", "eighths", "gallop", "off beat", "3-3-2", "stutter", "broken", "half"),
			{Name: "length", Title: "Length", Unit: "%", Min: 10, Max: 100, Default: 60},
			percentKnob("depth", "Depth", 0, 100),
			percentKnob("swing", "Swing", 0, 0),
			{Name: "smooth", Title: "Smooth", Unit: "ms", Min: 2, Max: 80, Default: 4, Log: true},
			spreadKnob(25),
		}})
}

// rhythms are the steps of each pattern that sound, the first on the left.
var rhythms = [...]uint16{
	0b1111111111111111,
	0b1010101010101010,
	0b1011101110111011,
	0b0010001000100010,
	0b1001001010010010,
	0b1111000011101000,
	0b1101101001011001,
	0b1111111100000000,
}

// slicer opens and shuts a gate in a pattern of sixteen steps, at a step a
// note of the tempo. Swing lengthens every other step; spread lets the right
// side play what the left leaves out.
type slicer struct {
	lfo   lfo
	knobs eased
	steps float32
	sides [2]struct {
		edge [2]float32
		gain slide
	}
}

func (z *slicer) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	pattern := rhythms[choice(p[2], len(rhythms))]
	for len(l) > 0 {
		n := min(len(l), span)
		k := z.knobs.span(p)
		z.lfo.span(hz, n)
		z.steps += z.lfo.hz.Value * float32(n) / Rate
		if z.steps >= 16 {
			z.steps -= 16
		}
		pair := int(z.steps) &^ 1
		step, at, size := pair, z.steps-float32(pair), 1+0.006*k[5]
		if at >= size {
			step, at, size = pair+1, at-size, 2-size
		}
		open := float32(0)
		if pattern<<step&0x8000 != 0 && (at < size*k[3]/100 || k[3] > 99.5) {
			open = 1
		}
		edge := min(1, float32(n)/(k[6]*0.5*Rate/1000))
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &z.sides[s]
			side.edge[0] += edge * (open + float32(s)*k[7]/100*(1-2*open) - side.edge[0])
			side.edge[1] += edge * (side.edge[0] - side.edge[1])
			side.gain.to(1.3*(1-k[4]/100*(1-side.edge[1])), n)
			for i := range x {
				x[i] *= side.gain.next()
			}
		}
		l, r = l[n:], r[n:]
	}
}
