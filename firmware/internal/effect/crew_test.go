package effect

import (
	"math"
	"testing"
	"time"
)

// Several cores make the same sound as one, a block later for each more.
func TestCrew(t *testing.T) {
	chain := func() *Chain {
		c := &Chain{}
		for i, name := range []string{"compressor", "overdrive", "eq", "chorus", "phaser", "delay", "reverb", "level"} {
			k := Find(name)
			c.Slots = append(c.Slots, NewSlot(uint32(i+1), k, k.New(), true, nil))
		}
		for _, s := range c.Twins() {
			s.Twin = s.Kind.New()
		}
		return c
	}
	for stages := 1; stages <= most; stages++ {
		one, many := chain(), chain()
		for _, s := range many.Slots {
			s.cost = 100 * time.Microsecond
		}
		var c crew
		c.take(many, many.plan(1550*time.Microsecond/time.Duration(stages)))
		if c.stages != stages {
			t.Fatalf("%d stages, not %d", c.stages, stages)
		}
		ctx, late := &Context{Tempo: 120}, (stages-1)*Frames
		want := make([]float32, len(testSound)+late)
		for at := 0; at+Frames <= len(testSound); at += Frames {
			var l, r, r2 [Frames]float32
			copy(l[:], testSound[at:])
			one.Process(l[:], r2[:], ctx)
			copy(want[at+late:], l[:])
			copy(l[:], testSound[at:])
			if c.process(l[:], r[:], ctx); l != [Frames]float32(want[at:]) {
				t.Fatalf("differs with %d stages at frame %d", stages, at)
			}
		}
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
