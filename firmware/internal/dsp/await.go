package dsp

import "sync/atomic"

// Await waits while p holds v, but at most for some microseconds. The core
// sleeps until another one writes to p.
func Await(p *atomic.Uint32, v uint32)
