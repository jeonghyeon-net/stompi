//go:build tamago

// Package update installs new versions of the program, from the web.
package update

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/clock"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Update struct {
	card     *disk.FS
	database *kv.DB
	state    *service.State[*proto.UpdateState]

	mu sync.Mutex // one update at a time
}

func New(version string, card *disk.FS, database *kv.DB) *Update {
	return &Update{card: card, database: database, state: service.NewState(&proto.UpdateState{Version: version})}
}

func (u *Update) Watch(context context.Context, _ *emptypb.Empty, stream proto.UpdateWatchServerStream) error {
	return u.state.Watch(context, stream.Send)
}

// Download takes the update at the URL, or the newest release without one.
func (u *Update) Download(context context.Context, request *proto.DownloadRequest) (*emptypb.Empty, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !strings.HasPrefix(request.Url, "http:") { // which has no certificate
		if err := clock.Wait(context, request.Time); err != nil {
			return service.Answer(err)
		}
	}
	if request.Url != "" {
		return service.Answer(u.fetch(request.Url))
	}
	return service.Answer(u.latest())
}

func (u *Update) Restart(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	time.AfterFunc(time.Second, board.Reboot)
	return &emptypb.Empty{}, nil
}
