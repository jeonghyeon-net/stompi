package rig

import (
	"io/fs"
	"sync"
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
	data, err := fs.ReadFile(s.card, name)
	if err == nil {
		s.keep(name, data)
	}
	return data, err
}

// put replaces a file by what f put on the card.
func (s *shelf) put(name string, data []byte, f func() error) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.size -= len(s.files[name])
	delete(s.files, name)
	err := f()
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
