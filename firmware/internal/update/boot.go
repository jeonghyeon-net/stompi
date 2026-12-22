//go:build tamago

package update

import (
	"bytes"
	"io"
	"log"
	"time"
	"unsafe"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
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

// runs reports whether this program came from the file. It compares the page
// with the build ID, which the program leaves as it was loaded.
func runs(card *disk.FS, name string) bool {
	const base, page, size = 0x200000, 0xf000, 0x1000
	file, err := card.Open(name)
	if err != nil {
		return false
	}
	defer file.Close()
	data := make([]byte, size)
	_, err = file.(io.ReaderAt).ReadAt(data, page)
	return err == nil && bytes.Equal(data, unsafe.Slice((*byte)(unsafe.Pointer(uintptr(base+page))), size))
}
