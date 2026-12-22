// Package gentle goes through much memory in small pieces, with pauses. The
// models that play lie in a cache that all cores share: whoever writes a MB at
// once throws them out, and the next blocks of sound come too late. None of it
// is for the audio loop.
package gentle

import (
	"iter"
	"strings"
	"time"
	"unsafe"
)

const (
	piece = 64 << 10 // bytes
	pause = 300 * time.Microsecond
)

// Pieces goes through x, and rests after each piece but the last.
func Pieces[T byte | float32](x []T) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		n := piece / int(unsafe.Sizeof(*new(T)))
		for len(x) > n {
			if !yield(x[:n]) {
				return
			}
			x = x[n:]
			Rest()
		}
		yield(x)
	}
}

// Rest is the pause, for between steps that go through much memory.
func Rest() { time.Sleep(pause) }

// Make is make, which would clear all of a long slice at once.
func Make[T byte | float32](n int) []T {
	x := blank[T](n)
	for part := range Pieces(x) {
		clear(part)
	}
	return x
}

// Clone is slices.Clone.
func Clone[T byte | float32](from []T) []T {
	x := blank[T](len(from))
	at := 0
	for part := range Pieces(x) {
		at += copy(part, from[at:])
	}
	return x
}

// blank returns a slice that holds anything. A strings.Builder is how Go gives
// memory that it has not cleared.
func blank[T byte | float32](n int) []T {
	size := n * int(unsafe.Sizeof(*new(T)))
	if size <= piece {
		return make([]T, n)
	}
	var b strings.Builder
	b.Grow(size)
	b.WriteByte(0)
	return unsafe.Slice((*T)(unsafe.Pointer(unsafe.StringData(b.String()))), n)
}
