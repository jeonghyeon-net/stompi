package rig

import (
	"io"
	"io/fs"
	"sync"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// shelf keeps the files that blocks played last, so that a chain with them need
// not wait for the card.
type shelf struct {
	card fs.FS

	mutex sync.Mutex
	files map[string][]byte
	size  int
}

// room is how many bytes the shelf holds. Once they are more, it starts again.
const room = 64 << 20

func (s *shelf) read(name string) ([]byte, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if data, ok := s.files[name]; ok {
		return data, nil
	}
	data, err := read(s.card, name)
	if err == nil {
		s.keep(name, data)
	}
	return data, err
}

func read(card fs.FS, name string) ([]byte, error) {
	file, err := card.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	information, err := file.Stat()
	if err != nil {
		return nil, err
	}
	data := gentle.Make[byte](int(information.Size()))
	for part := range gentle.Pieces(data) {
		if _, err := io.ReadFull(file, part); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// put replaces a file by what change puts on the card.
func (s *shelf) put(name string, data []byte, change func() error) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.size -= len(s.files[name])
	delete(s.files, name)
	err := change()
	if err == nil && data != nil {
		s.keep(name, data)
	}
	return err
}

func (s *shelf) keep(name string, data []byte) {
	if s.size += len(data); s.files == nil || s.size > room {
		s.files, s.size = map[string][]byte{}, len(data)
	}
	s.files[name] = data
}
