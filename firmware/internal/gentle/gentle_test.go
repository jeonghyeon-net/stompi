package gentle

import (
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestMake(t *testing.T) {
	const count = 300_000
	for range 20 { // in memory that was used before
		dirty := make([]float32, count)
		for i := range dirty {
			dirty[i] = 1
		}
		runtime.KeepAlive(dirty)
		runtime.GC()
		values := Make[float32](count)
		if len(values) != count || slices.ContainsFunc(values, func(value float32) bool { return value != 0 }) {
			t.Fatal("not cleared")
		}
		values[0], values[count-1] = 1, 2
		runtime.GC()
		if copied := Clone(values); !slices.Equal(values, copied) {
			t.Fatal("not the same")
		}
	}
	if none := Make[byte](0); len(none) != 0 {
		t.Errorf("%d bytes for none", len(none))
	}
}

func TestPieces(t *testing.T) {
	values := make([]byte, 5*piece/2)
	start, sizes := time.Now(), []int{}
	for part := range Pieces(values) {
		sizes = append(sizes, len(part))
	}
	if !slices.Equal(sizes, []int{piece, piece, piece / 2}) || time.Since(start) < 2*pause {
		t.Errorf("pieces of %v in %v", sizes, time.Since(start))
	}
}
