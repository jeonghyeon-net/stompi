package service

import (
	"log"
	"sync"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
)

// Later writes to a database what need not be there at once, such as a level
// that still turns: half a second after the first change, the last value of each.
type Later struct {
	Database *kv.DB

	mutex   sync.Mutex
	waiting map[string][]byte
}

func (l *Later) Put(key string, value []byte) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.waiting == nil {
		l.waiting = map[string][]byte{}
		time.AfterFunc(time.Second/2, l.Write)
	}
	l.waiting[key] = value
}

// Write writes what waits.
func (l *Later) Write() {
	l.mutex.Lock()
	var batch kv.Batch
	for key, value := range l.waiting {
		batch.Put(key, value)
	}
	l.waiting = nil
	l.mutex.Unlock()
	if err := l.Database.Write(&batch); err != nil {
		log.Print("database: ", err)
	}
}
