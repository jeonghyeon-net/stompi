//go:build tamago

// Package update installs new versions of the program, from the phone or from
// the web.
package update

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Update struct {
	card  *disk.FS
	db    *kv.DB
	state *service.State[*proto.UpdateState]

	mu     sync.Mutex // one update at a time
	upload bytes.Buffer
}

func New(version string, card *disk.FS, db *kv.DB) *Update {
	return &Update{card: card, db: db, state: service.NewState(&proto.UpdateState{Version: version})}
}

func (u *Update) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.UpdateWatchServerStream) error {
	return u.state.Watch(ctx, stream.Send)
}

// Upload takes an update in pieces, in order.
func (u *Update) Upload(_ context.Context, r *proto.UploadRequest) (*emptypb.Empty, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r.Offset == 0 {
		u.upload.Reset()
	}
	if int(r.Offset) != u.upload.Len() {
		return service.Answer(fmt.Errorf("expected byte %d", u.upload.Len()))
	}
	u.upload.Write(r.Data)
	if !r.Last {
		return service.Answer(nil)
	}
	return service.Answer(u.install(&u.upload))
}

// Download takes the update at the URL, or the newest release without one.
func (u *Update) Download(_ context.Context, r *proto.DownloadRequest) (*emptypb.Empty, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r.Url != "" {
		return service.Answer(u.fetch(r.Url))
	}
	return service.Answer(u.latest())
}

func (u *Update) Restart(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	time.AfterFunc(time.Second, board.Reboot)
	return &emptypb.Empty{}, nil
}
