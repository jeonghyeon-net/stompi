package shared

import (
	"errors"
	"runtime"
	"testing"
)

func TestThings(t *testing.T) {
	var things Things[string, [1000]int]
	made := 0
	get := func(key string) *[1000]int {
		thing, err := things.Get(key, func() (*[1000]int, error) {
			made++
			return new([1000]int), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return thing
	}
	first, second := get("a"), get("a")
	if first != second || get("b") == first || made != 2 {
		t.Errorf("%d made for a, a and b", made)
	}
	runtime.KeepAlive(first)
	runtime.GC()
	if get("a"); made != 3 || len(things.known) != 1 {
		t.Errorf("%d made once nobody has any, %d known", made, len(things.known))
	}
	if _, err := things.Get("c", func() (*[1000]int, error) { return nil, errors.New("no") }); err == nil {
		t.Error("no error")
	}
}
