//go:build tamago

// Package update installs new versions of the program, from the phone or from
// GitHub.
package update

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"sync"
	"time"
	"unsafe"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/stompi/firmware/internal/gen"
	"github.com/jeonghyeon-net/stompi/firmware/internal/state"
	"google.golang.org/protobuf/types/known/emptypb"
)

// An update moves through these names. At the next start the firmware of the
// Pi is asked to run it once, which tryboot.txt describes. If it works it takes
// the place of the old program, if not the old one starts again. The firmware
// also runs kernel8.img when there is no kernel_2712.img, so the power may fail
// at any time.
const (
	incoming = "update.tmp"
	ready    = "update.img"
	trial    = "kernel8.img"
	current  = "kernel_2712.img"
)

// undecided starts the old program again when an update does not get as far
// as being kept: Keep stops it.
var undecided *time.Timer

// Try starts the pedal again if an update is ready.
func Try(card *disk.FS) error {
	if _, err := card.Stat(ready); err == nil {
		if err := card.Rename(ready, trial); err != nil {
			return err
		}
		board.Firmware(0x38064, 1) // SET_REBOOT_FLAGS: tryboot
		board.Reboot()
	}
	if runs(card, current) && card.Remove(trial) == nil {
		log.Print("the update did not work")
	}
	if runs(card, trial) {
		undecided = time.AfterFunc(time.Minute, board.Reboot)
	}
	return nil
}

// runs reports whether this program came from the file. It compares the page
// with the build ID, which the program leaves as it was loaded.
func runs(card *disk.FS, name string) bool {
	const base, page, size = 0x200000, 0xf000, 0x1000
	f, err := card.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, size)
	_, err = f.(io.ReaderAt).ReadAt(b, page)
	return err == nil && bytes.Equal(b, unsafe.Slice((*byte)(unsafe.Pointer(uintptr(base+page))), size))
}

type Update struct {
	card  *disk.FS
	db    *kv.DB
	state *state.State[*gen.UpdateState]

	mu     sync.Mutex
	upload bytes.Buffer
}

func New(version string, card *disk.FS, db *kv.DB) *Update {
	return &Update{card: card, db: db, state: state.New(&gen.UpdateState{Version: version})}
}

// Keep makes an update that works permanent.
func (u *Update) Keep() error {
	if !runs(u.card, trial) {
		return nil
	}
	if err := u.card.Rename(trial, current); err != nil {
		return err
	}
	undecided.Stop()
	return nil
}

// Daily looks for a new version on GitHub.
func (u *Update) Daily(link *network.Interface) error {
	for ; ; time.Sleep(time.Minute) {
		if link.Wait(time.Minute) != nil {
			continue
		}
		if _, err := u.Download(context.Background(), &gen.DownloadRequest{}); err != nil {
			log.Print(err)
			continue
		}
		time.Sleep(24 * time.Hour)
	}
}

func (u *Update) Watch(ctx context.Context, _ *emptypb.Empty, stream gen.UpdateWatchServerStream) error {
	return u.state.Watch(ctx, stream.Send)
}

func (u *Update) Upload(_ context.Context, r *gen.UploadRequest) (*emptypb.Empty, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r.Offset == 0 {
		u.upload.Reset()
	}
	if int(r.Offset) != u.upload.Len() {
		return state.Answer(fmt.Errorf("expected byte %d", u.upload.Len()))
	}
	u.upload.Write(r.Data)
	if !r.Last {
		return state.Answer(nil)
	}
	return state.Answer(u.install(&u.upload))
}

func (u *Update) Download(_ context.Context, r *gen.DownloadRequest) (*emptypb.Empty, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r.Url != "" {
		return state.Answer(u.fetch(r.Url))
	}
	return state.Answer(u.download())
}

func (u *Update) Restart(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	time.AfterFunc(time.Second, board.Reboot)
	return &emptypb.Empty{}, nil
}

var web = http.Client{Timeout: 10 * time.Minute}

func (u *Update) download() error {
	const releases = "https://github.com/jeonghyeon-net/stompi/releases/"
	if err := network.SetClock("pool.ntp.org"); err != nil {
		return err
	}
	r, err := web.Head(releases + "latest")
	if err != nil {
		return err
	}
	r.Body.Close()
	latest := path.Base(r.Request.URL.Path) // it leads to releases/tag/…
	had, _ := u.db.Get("downloaded")        // perhaps it did not work
	if latest == u.state.Get().Version || latest == string(had) {
		return nil
	}
	if err := u.fetch(releases + "download/" + latest + "/stompi.update"); err != nil {
		return err
	}
	return u.db.Put("downloaded", []byte(latest))
}

func (u *Update) fetch(url string) error {
	r, err := web.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New(r.Status)
	}
	return u.install(r.Body)
}

// install unpacks an update for the next start.
func (u *Update) install(r io.Reader) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	image := bufio.NewReader(z)
	if head, err := image.Peek(60); err != nil || string(head[56:]) != "ARM\x64" {
		return errors.New("this is not an update for stompi")
	}
	f, err := u.card.Create(incoming)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, image)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := u.card.Rename(incoming, ready); err != nil {
		return err
	}
	u.state.Change(func(n *gen.UpdateState) { n.Ready = true })
	return nil
}
