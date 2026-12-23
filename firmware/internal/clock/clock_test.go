package clock

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// TestWait has several fetches wait at once, in a pedal that starts in 1970.
func TestWait(t *testing.T) {
	today := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name     string
		internet time.Duration // until it tells the time, or 0 for never
		phone    time.Time
		gone     time.Duration // until the phone gives up, or 0 for never
		waits    time.Duration
		fails    bool
	}{
		{name: "internet", internet: 3 * time.Second, phone: today.AddDate(1, 0, 0), waits: 3 * time.Second},
		{name: "phone", phone: today, waits: patience},
		{name: "neither", phone: time.Unix(0, 0), waits: patience, fails: true},
		{name: "phone without the time", phone: time.Unix(1000, 0), waits: patience, fails: true},
		{name: "gone", phone: today, gone: time.Second, waits: time.Second, fails: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var wall atomic.Int64 // ahead of the time that runs the timers, as in the board
				start := time.Now()
				wall.Store(-start.UnixNano())
				now = func() time.Time { return time.Unix(0, time.Now().UnixNano()+wall.Load()) }
				set = func(to time.Time) { wall.Store(to.UnixNano() - time.Now().UnixNano()) }
				defer func() { now, set = time.Now, nil }()

				if test.internet > 0 {
					time.AfterFunc(test.internet, func() { set(today.Add(test.internet)) })
				}
				context, cancel := context.WithCancel(t.Context())
				defer cancel()
				if test.gone > 0 {
					time.AfterFunc(test.gone, cancel)
				}
				var fetches sync.WaitGroup
				for range 3 {
					fetches.Go(func() {
						err := Wait(context, uint32(test.phone.Unix()))
						if waited := time.Since(start); (err != nil) != test.fails || waited < test.waits || waited > test.waits+time.Second/5 {
							t.Errorf("%v after %v", err, waited)
						}
					})
				}
				fetches.Wait()
				if test.fails {
					return
				}
				if off := now().Sub(today.Add(time.Since(start))).Abs(); off > time.Second {
					t.Errorf("the clock is off by %v", off)
				}
				again := time.Now()
				if err := Wait(context, 0); err != nil || time.Since(again) > 0 {
					t.Errorf("%v after %v, though the time is known", err, time.Since(again))
				}
			})
		})
	}
}
