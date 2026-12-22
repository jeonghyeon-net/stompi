package gentle

import (
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestMake(t *testing.T) {
	const n = 300_000
	for range 20 { // in memory that was used before
		dirty := make([]float32, n)
		for i := range dirty {
			dirty[i] = 1
		}
		runtime.KeepAlive(dirty)
		runtime.GC()
		x := Make[float32](n)
		if len(x) != n || slices.ContainsFunc(x, func(v float32) bool { return v != 0 }) {
			t.Fatal("not cleared")
		}
		x[0], x[n-1] = 1, 2
		runtime.GC()
		if y := Clone(x); !slices.Equal(x, y) {
			t.Fatal("not the same")
		}
	}
	if x := Make[byte](0); len(x) != 0 {
		t.Errorf("%d bytes for none", len(x))
	}
}

func TestPieces(t *testing.T) {
	x := make([]byte, 5*piece/2)
	start, sizes := time.Now(), []int{}
	for part := range Pieces(x) {
		sizes = append(sizes, len(part))
	}
	if !slices.Equal(sizes, []int{piece, piece, piece / 2}) || time.Since(start) < 2*pause {
		t.Errorf("pieces of %v in %v", sizes, time.Since(start))
	}
}
