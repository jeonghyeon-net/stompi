// Package panel looks after the button and the light. A short press switches the bypass, a
// long one lets a new phone or controller in. For who wants that, the button works the
// looper instead, and only a very long press lets somebody in.
package panel

import "time"

const (
	tick     = 2 * time.Millisecond
	bounce   = 10 * time.Millisecond
	long     = time.Second
	veryLong = 5 * time.Second
)

// button is one that somebody looks at all the time.
type button struct {
	push         func(down bool, at time.Time) bool // reports whether it works the looper
	bypass, pair func()

	down, pushed, taken, done bool
	since                     time.Time // it is down
}

func (b *button) look(down bool, now time.Time) {
	switch held := now.Sub(b.since); {
	case down && !b.down:
		*b = button{push: b.push, bypass: b.bypass, pair: b.pair, down: true, since: now}
	case down && !b.pushed && held >= bounce:
		b.pushed, b.taken = true, b.push(true, b.since)
	case down && !b.done && (held >= veryLong || held >= long && !b.taken):
		b.done = true
		b.pair()
	case !down && b.down:
		b.down = false
		if b.taken {
			b.push(false, now)
		} else if b.pushed && !b.done {
			b.bypass()
		}
	}
}
