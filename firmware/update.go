//go:build tamago

package main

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
	"time"
	"unsafe"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/stompi/firmware/gen"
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

// tryUpdate starts the pedal again if an update is ready.
func (p *pedal) tryUpdate() error {
	if _, err := p.card.Stat(ready); err == nil {
		if err := p.card.Rename(ready, trial); err != nil {
			return err
		}
		board.Firmware(0x38064, 1) // SET_REBOOT_FLAGS: tryboot
		board.Reboot()
	}
	if p.runs(current) && p.card.Remove(trial) == nil {
		log.Print("the update did not work")
	}
	return nil
}

// keepUpdate makes an update that works permanent.
func (p *pedal) keepUpdate() error {
	if !p.runs(trial) {
		return nil
	}
	return p.card.Rename(trial, current)
}

// runs reports whether this program came from the file. It compares the page
// with the build ID, which the program leaves as it was loaded.
func (p *pedal) runs(name string) bool {
	const base, page, size = 0x200000, 0xf000, 0x1000
	f, err := p.card.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, size)
	_, err = f.(io.ReaderAt).ReadAt(b, page)
	return err == nil && bytes.Equal(b, unsafe.Slice((*byte)(unsafe.Pointer(uintptr(base+page))), size))
}

// install unpacks an update for the next start.
func (p *pedal) install(r io.Reader) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	image := bufio.NewReader(z)
	if head, err := image.Peek(60); err != nil || string(head[56:]) != "ARM\x64" {
		return errors.New("this is not an update for stompi")
	}
	f, err := p.card.Create(incoming)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, image)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := p.card.Rename(incoming, ready); err != nil {
		return err
	}
	p.change(func(s *state) { s.update.Ready = true })
	return nil
}

func (p *pedal) Upload(_ context.Context, r *gen.UploadRequest) (*emptypb.Empty, error) {
	p.updating.Lock()
	defer p.updating.Unlock()
	if r.Offset == 0 {
		p.upload.Reset()
	}
	if int(r.Offset) != p.upload.Len() {
		return answer(fmt.Errorf("expected byte %d", p.upload.Len()))
	}
	p.upload.Write(r.Data)
	if !r.Last {
		return answer(nil)
	}
	return answer(p.install(&p.upload))
}

func (p *pedal) Restart(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	time.AfterFunc(time.Second, board.Reboot)
	return &emptypb.Empty{}, nil
}

func (p *pedal) Download(_ context.Context, r *gen.DownloadRequest) (*emptypb.Empty, error) {
	p.updating.Lock()
	defer p.updating.Unlock()
	if r.GetUrl() != "" {
		return answer(p.fetch(r.Url))
	}
	return answer(p.download())
}

var web = http.Client{Timeout: 10 * time.Minute}

func (p *pedal) download() error {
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
	had, _ := p.db.Get("downloaded")        // perhaps it did not work
	if latest == p.now().update.Version || latest == string(had) {
		return nil
	}
	if err := p.fetch(releases + "download/" + latest + "/stompi.update"); err != nil {
		return err
	}
	return p.db.Put("downloaded", []byte(latest))
}

func (p *pedal) fetch(url string) error {
	r, err := web.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New(r.Status)
	}
	return p.install(r.Body)
}
