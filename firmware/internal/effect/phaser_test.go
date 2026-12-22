package effect

import "testing"

func TestPhaserNotches(t *testing.T) {
	hz := spread(4000)
	for stages := range 6 {
		db := response(t, "phaser", map[string]float32{"depth": 0, "feedback": 0, "spread": 0, "center": 1000, "stages": float32(stages)}, hz)
		notches := 0
		for i := 1; i+1 < len(db); i++ {
			if db[i] < db[i-1] && db[i] <= db[i+1] && db[i] < -20 {
				notches++
			}
		}
		if want := stages + 1; notches != want {
			t.Errorf("%d stages cut %d notches, want %d", 2*(stages+1), notches, want)
		}
	}
}

func TestPhaserStages(t *testing.T) {
	switchClicks(t, "phaser", "stages", map[string]float32{"feedback": 60})
}
