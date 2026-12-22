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

// Pieces goes through values, and rests after each piece but the last.
func Pieces[T byte | float32](values []T) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		count := piece / int(unsafe.Sizeof(*new(T)))
		for len(values) > count {
			if !yield(values[:count]) {
				return
			}
			values = values[count:]
			Rest()
		}
		yield(values)
	}
}

// Rest is the pause, for between steps that go through much memory.
func Rest() { time.Sleep(pause) }

// Make is make, which would clear all of a long slice at once.
func Make[T byte | float32](count int) []T {
	values := blank[T](count)
	for part := range Pieces(values) {
		clear(part)
	}
	return values
}

// Clone is slices.Clone.
func Clone[T byte | float32](from []T) []T {
	values := blank[T](len(from))
	at := 0
	for part := range Pieces(values) {
		at += copy(part, from[at:])
	}
	return values
}

// blank returns a slice that holds anything. A strings.Builder is how Go gives
// memory that it has not cleared.
func blank[T byte | float32](count int) []T {
	size := count * int(unsafe.Sizeof(*new(T)))
	if size <= piece {
		return make([]T, count)
	}
	var builder strings.Builder
	builder.Grow(size)
	builder.WriteByte(0)
	return unsafe.Slice((*T)(unsafe.Pointer(unsafe.StringData(builder.String()))), count)
}
