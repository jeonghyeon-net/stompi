// Package clock knows whether the pedal has the time. Without a battery it starts
// in 1970, when no certificate is valid.
package clock

import (
	"context"
	"errors"
	"time"
)

// patience is long enough for the internet to tell the time, even if a packet is lost.
const patience = 10 * time.Second

var (
	now = time.Now
	set func(time.Time) // the clock of the board
)

func known(now time.Time) bool { return now.Year() > 2025 }

// Wait waits until the pedal has the time, which TLS needs. If the internet does not
// tell it, as some routers keep it from doing, that of the phone counts, in seconds
// since 1970, or 0 from an older app.
func Wait(context context.Context, phone uint32) error {
	for asked := time.Now(); !known(now()); {
		if waited := time.Since(asked); waited >= patience {
			told := time.Unix(int64(phone), 0).Add(waited)
			if !known(told) {
				return errors.New("the pedal still waits for the internet to tell it the time: try again in a minute")
			}
			set(told)
			return nil
		}
		select {
		case <-time.After(time.Second / 10):
		case <-context.Done():
			return context.Err()
		}
	}
	return nil
}
