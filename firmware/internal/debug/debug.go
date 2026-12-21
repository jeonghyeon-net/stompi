//go:build tamago

// Package debug tells the phone what went on in the pedal.
package debug

import "sync"

type Debug struct {
	mu       sync.Mutex
	log      []byte
	dropouts func() uint64
}

func New(dropouts func() uint64) *Debug { return &Debug{dropouts: dropouts} }
