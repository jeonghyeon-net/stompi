// Package storage divides the SD card. The Pi starts from the first partition,
// which is small and also takes the database and updates. The files that blocks
// play have a second one, with the rest of the card.
package storage

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log"
	"path"

	"github.com/jeonghyeon-net/go-raspi5/disk"
)

const (
	worthwhile = 256 << 20 // bytes for a second partition, or there is none
	reserved   = 32 << 20  // bytes of the first partition, for updates
	unfinished = ".part"
)

type Storage struct {
	Boot    *disk.FS
	tones   *disk.FS // nil if there is none, or none that works
	device  disk.Device
	folders []string
}

// Files is one of the partitions, for the files that blocks play.
type Files struct {
	*disk.FS
	reserved int64
}

func (f Files) Create(name string) (io.WriteCloser, error) { return f.FS.Create(name) }

func (f Files) Space() (free, total int64, err error) {
	free, total, err = f.FS.Space()
	return max(free-f.reserved, 0), total, err
}

// Open opens the card, which has the files that blocks play in folders.
func Open(device disk.Device, folders []string) (*Storage, error) {
	boot, err := disk.Open(device)
	if err != nil {
		return nil, err
	}
	partitions, err := disk.Partitions(device)
	if err != nil {
		return nil, err
	}
	storage := &Storage{Boot: boot, device: device, folders: folders}
	if len(partitions) == 2 && partitions[1].Type == "0c" {
		if storage.tones, err = disk.Open(partitions[1]); err != nil {
			log.Print("storage: the second partition: ", err)
		}
	}
	return storage, nil
}

// Files returns the first partition until the second one has all of its files.
func (s *Storage) Files() Files {
	if s.tones == nil || len(s.missing(s.Boot, s.tones)) > 0 && len(s.missing(s.tones, s.Boot)) == 0 {
		return Files{s.Boot, reserved}
	}
	return Files{s.tones, 0}
}

// Grow adds the second partition to a card that has only the first one.
func (s *Storage) Grow() error {
	partitions, err := disk.Partitions(s.device)
	if err != nil || len(partitions) != 1 {
		return err
	}
	first := partitions[0]
	if first.Number != 1 || first.Type != "0c" || s.device.Size()-first.Start-first.Size() < worthwhile {
		return nil
	}
	second, err := disk.AddPartition(s.device, "TONES")
	if err != nil {
		return err
	}
	s.tones, err = disk.Open(second)
	return err
}

// Move brings the files to the second partition, has the pedal use them there,
// and removes the old ones. After a power cut it goes on where it was.
func (s *Storage) Move(use func(Files)) error {
	if s.tones == nil {
		return nil
	}
	for _, name := range s.missing(s.Boot, s.tones) {
		if err := s.copy(name); err != nil {
			return err
		}
	}
	use(Files{s.tones, 0})
	var err error
	for _, folder := range s.folders {
		entries, _ := s.Boot.ReadDir(folder) // there may be none
		for _, entry := range entries {
			name := path.Join(folder, entry.Name())
			if _, missing := s.tones.Stat(name); missing == nil || path.Ext(name) == unfinished {
				err = errors.Join(err, s.Boot.Remove(name))
			}
		}
	}
	return err
}

// copy brings a file to the second partition, where it gets its name only once
// it is complete.
func (s *Storage) copy(name string) error {
	data, err := fs.ReadFile(s.Boot, name)
	if err != nil {
		return err
	}
	if err := s.tones.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	if err := s.tones.WriteFile(name+unfinished, data, 0o644); err != nil {
		return err
	}
	if copied, err := fs.ReadFile(s.tones, name+unfinished); err != nil || !bytes.Equal(copied, data) {
		return errors.Join(errors.New("storage: the copy of "+name+" is damaged"), err)
	}
	return s.tones.Rename(name+unfinished, name)
}

// missing lists the files on one partition that the other one lacks.
func (s *Storage) missing(from, to *disk.FS) (names []string) {
	for _, folder := range s.folders {
		entries, _ := from.ReadDir(folder) // there may be none
		for _, entry := range entries {
			name := path.Join(folder, entry.Name())
			if _, err := to.Stat(name); err != nil && !entry.IsDir() && path.Ext(name) != unfinished {
				names = append(names, name)
			}
		}
	}
	return names
}
