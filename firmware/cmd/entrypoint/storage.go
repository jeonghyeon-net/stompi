//go:build tamago

package main

import (
	"os"

	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/sd"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/storage"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
)

// open opens the card, where an update may be waiting, and the database on it,
// which is kept in two files.
func open() (*storage.Storage, *kv.DB, error) {
	device, err := sd.Open()
	if err != nil {
		return nil, nil, err
	}
	card, err := storage.Open(device, rig.Folders())
	if err != nil {
		return nil, nil, err
	}
	if err := update.Try(card.Boot); err != nil {
		return nil, nil, err
	}
	var files [2]*disk.File
	for i, name := range []string{"stompi.db", "stompi.db2"} {
		if files[i], err = card.Boot.OpenFile(name, os.O_RDWR|os.O_CREATE, 0); err != nil {
			return nil, nil, err
		}
	}
	database, err := kv.Open(files[0], files[1])
	return card, database, err
}
