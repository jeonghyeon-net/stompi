//go:build tamago

// Package debug tells the phone what went on in the pedal.
package debug

import "sync"

// Sound is what debug asks of the audio loop.
type Sound interface {
	Dropouts() uint64
	Load() (mean, most float32)
	Faults() uint64
	Input() float32
	Crew() (alone uint64, held float32, fetches uint64)
}

type Debug struct {
	mu    sync.Mutex
	log   []byte
	sound Sound
}

func New(sound Sound) *Debug { return &Debug{sound: sound} }
