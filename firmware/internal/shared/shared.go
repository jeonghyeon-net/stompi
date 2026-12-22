// Package shared keeps one of each thing that many blocks need, such as a file
// that several of them play.
package shared

import (
	"sync"
	"weak"
)

// Things finds a thing by its key for as long as somebody uses it.
type Things[Key comparable, Thing any] struct {
	mutex sync.Mutex
	known map[Key]weak.Pointer[Thing]
}

// Get returns the thing of a key, which it makes if nobody has it. Who waits for
// one thing does not keep others waiting.
func (t *Things[Key, Thing]) Get(key Key, create func() (*Thing, error)) (*Thing, error) {
	if thing := t.find(key, nil); thing != nil {
		return thing, nil
	}
	thing, err := create()
	if err != nil {
		return nil, err
	}
	return t.find(key, thing), nil
}

// find returns the thing that is known, or else made, which is known from then on.
func (t *Things[Key, Thing]) find(key Key, made *Thing) *Thing {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if thing := t.known[key].Value(); thing != nil || made == nil {
		return thing
	}
	if t.known == nil {
		t.known = map[Key]weak.Pointer[Thing]{}
	}
	for key, thing := range t.known {
		if thing.Value() == nil {
			delete(t.known, key)
		}
	}
	t.known[key] = weak.Make(made)
	return made
}
