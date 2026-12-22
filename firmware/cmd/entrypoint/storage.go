//go:build tamago

package main

import (
	"io"
	"os"

	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/sd"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
)

// files is the card as the rig uses it.
type files struct{ *disk.FS }

func (f files) Create(name string) (io.WriteCloser, error) { return f.FS.Create(name) }

// storage opens the card, where an update may be waiting, and the database
// on it, which is kept in two files.
func storage() (*disk.FS, *kv.DB, error) {
	card, err := sd.Open()
	if err != nil {
		return nil, nil, err
	}
	fs, err := disk.Open(card)
	if err != nil {
		return nil, nil, err
	}
	if err := update.Try(fs); err != nil {
		return nil, nil, err
	}
	var files [2]*disk.File
	for i, name := range []string{"stompi.db", "stompi.db2"} {
		if files[i], err = fs.OpenFile(name, os.O_RDWR|os.O_CREATE, 0); err != nil {
			return nil, nil, err
		}
	}
	database, err := kv.Open(files[0], files[1])
	return fs, database, err
}
