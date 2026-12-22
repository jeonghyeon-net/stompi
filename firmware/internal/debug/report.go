//go:build tamago

package debug

import (
	"context"
	"math"
	"runtime/metrics"
	"slices"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (d *Debug) Get(context.Context, *emptypb.Empty) (*proto.DebugReport, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	input := d.sound.Input() // Load starts it again
	mean, most := d.sound.Load()
	alone, held, fetches := d.sound.Crew()
	memory := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/sched/pauses/total/gc:seconds"}}
	metrics.Read(memory)
	return &proto.DebugReport{
		Log:         string(d.log[max(0, len(d.log)-16<<10):]),
		Temperature: float64(board.Temperature()) / 1000,
		Dropouts:    d.sound.Dropouts(),
		Load:        mean,
		MostLoad:    most,
		Faults:      d.sound.Faults(),
		Input:       float32(20 * math.Log10(max(float64(input), 1e-6))),
		Alone:       alone,
		Held:        held,
		Memory:      memory[0].Value.Uint64(),
		Collections: memory[1].Value.Uint64(),
		Fetches:     fetches,
		Pause:       longest(memory[2].Value.Float64Histogram()) * 1000,
	}, nil
}

func longest(pauses *metrics.Float64Histogram) float32 {
	for i, count := range slices.Backward(pauses.Counts) {
		if count > 0 {
			return float32(pauses.Buckets[i])
		}
	}
	return 0
}
