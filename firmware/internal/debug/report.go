//go:build tamago

package debug

import (
	"context"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (d *Debug) Get(context.Context, *emptypb.Empty) (*proto.DebugReport, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	mean, most := d.sound.Load()
	return &proto.DebugReport{
		Log:         string(d.log),
		Temperature: float64(board.Temperature()) / 1000,
		Dropouts:    d.sound.Dropouts(),
		Load:        mean,
		MostLoad:    most,
		Faults:      d.sound.Faults(),
	}, nil
}
