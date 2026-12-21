//go:build tamago

// Package debug tells the phone what went on in the pedal.
package debug

import (
	"context"
	"sync"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/gen"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Debug struct {
	mu       sync.Mutex
	log      []byte
	dropouts func() uint64
}

func New(dropouts func() uint64) *Debug { return &Debug{dropouts: dropouts} }

// Write keeps the end of the log.
func (d *Debug) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.log = append(d.log, b...)
	d.log = d.log[max(0, len(d.log)-16<<10):]
	return len(b), nil
}

func (d *Debug) Get(context.Context, *emptypb.Empty) (*gen.DebugReport, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return &gen.DebugReport{
		Log:         string(d.log),
		Temperature: float64(board.Temperature()) / 1000,
		Dropouts:    d.dropouts(),
	}, nil
}
