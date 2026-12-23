package panel

import (
	"slices"
	"testing"
	"time"
)

func TestButton(t *testing.T) {
	for _, test := range []struct {
		looper bool
		held   time.Duration
		want   []string
	}{
		{false, 4 * time.Millisecond, nil},
		{false, 100 * time.Millisecond, []string{"bypass"}},
		{false, 1200 * time.Millisecond, []string{"pair"}},
		{true, 4 * time.Millisecond, nil},
		{true, 100 * time.Millisecond, []string{"down", "up"}},
		{true, 1200 * time.Millisecond, []string{"down", "up"}},
		{true, 5200 * time.Millisecond, []string{"down", "pair", "up"}},
	} {
		var did []string
		came := time.Now()
		button := button{
			push: func(down bool, at time.Time) bool {
				if down && !at.Equal(came) {
					t.Errorf("pressed %v late", at.Sub(came))
				}
				if test.looper {
					did = append(did, map[bool]string{true: "down", false: "up"}[down])
				}
				return test.looper
			},
			bypass: func() { did = append(did, "bypass") },
			pair:   func() { did = append(did, "pair") },
		}
		for at := time.Duration(0); at < test.held+time.Second; at += tick {
			button.look(at < test.held, came.Add(at))
		}
		if !slices.Equal(did, test.want) {
			t.Errorf("looper %v, held for %v: %q, want %q", test.looper, test.held, did, test.want)
		}
	}
}
