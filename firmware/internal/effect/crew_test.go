package effect

import (
	"math"
	"testing"
	"time"
)

// Several cores make the same sound as one, also when the stages move.
func TestCrew(t *testing.T) {
	kinds := []string{"compressor", "overdrive", "eq", "chorus", "phaser", "delay", "reverb", "level"}
	chain := func() *Chain {
		c := &Chain{}
		for i, name := range kinds {
			k := Find(name)
			c.Slots = append(c.Slots, NewSlot(uint32(i+1), k, k.New(), true, nil))
		}
		for _, s := range c.Twins() {
			s.Twin = s.Kind.New()
		}
		return c
	}
	one, many := chain(), chain()
	var c crew
	ctx := &Context{Tempo: 120}
	guitar := testSound
	const n = 64
	var worst float64
	for at := 0; at+n <= len(guitar); at += n {
		var l, r, l2, r2 [n]float32
		copy(l[:], guitar[at:])
		copy(l2[:], guitar[at:])
		for from := 0; from < n; from += n / pieces {
			one.Process(l[from:from+n/pieces], r[from:from+n/pieces], ctx)
		}
		for i, s := range many.Slots {
			s.cost = time.Duration(1+(at/n/50+i)%5) * 100 * time.Microsecond
		}
		c.blocks = 1 // plan again
		if c.process(many, l2[:], r2[:], ctx); c.stages != most {
			t.Fatalf("%d stages", c.stages)
		}
		for i := range l {
			worst = max(worst, math.Abs(float64(l[i]-l2[i])), math.Abs(float64(r[i]-r2[i])))
		}
	}
	if worst != 0 {
		t.Errorf("differs by %g", worst)
	}
}

// Kinds sound the same however the frames are cut into blocks.
func TestBlockSize(t *testing.T) {
	guitar := testSound
	for _, k := range Kinds() {
		if k.Files != "" {
			continue
		}
		play := func(n int) []float32 {
			s := NewSlot(1, k, k.New(), true, nil)
			c, ctx := &Chain{Slots: []*Slot{s}}, &Context{Tempo: 120}
			out, r := append([]float32(nil), guitar...), make([]float32, len(guitar))
			for at := 0; at+64 <= len(out); at += 64 {
				for from := at; from < at+64; from += n {
					c.Process(out[from:from+n], r[from:from+n], ctx)
				}
			}
			return out
		}
		whole, cut := play(64), play(16)
		var sound, off float64
		for i := Rate / 2; i < len(whole); i++ { // smoothed knobs have arrived
			sound += float64(whole[i] * whole[i])
			off += float64((whole[i] - cut[i]) * (whole[i] - cut[i]))
		}
		if dB := 10 * math.Log10(off/sound+1e-20); dB > -40 {
			t.Errorf("%s differs by %.0f dB in blocks of 16", k.Name, dB)
		}
	}
}
