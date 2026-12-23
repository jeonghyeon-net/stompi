package rig

import (
	"sync"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// arrival is a message that came, or something else that happens to a controller.
type arrival struct {
	source  string
	message midi.Message
	at      time.Time
	left    bool // the controller is gone
	missed  bool // and has been for a while
	long    int  // the foot is still on the switch of this press
	lifts   bool // the controller tells when the foot goes
}

// queue holds the messages while the rig is busy, for example with loading a preset. Who
// puts one in never waits. When many wait, the newest position of an expression
// pedal takes the place of the one before, so that no press is lost.
type queue struct {
	mutex        sync.Mutex
	came         sync.Cond
	waiting      [1024]arrival
	first, count int
	busy         bool // with the one that was taken last
}

func newQueue() *queue {
	queue := &queue{}
	queue.came.L = &queue.mutex
	return queue
}

func (q *queue) at(place int) *arrival { return &q.waiting[(q.first+place)%len(q.waiting)] }

func (q *queue) put(next arrival) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if q.count > 64 && between0And127(next.message) {
		for place := q.count - 1; place > q.count-1-pedals; place-- {
			old := q.at(place)
			if old.source == next.source && old.message.Status == next.message.Status &&
				old.message.Data[0] == next.message.Data[0] {
				if between0And127(old.message) {
					*old = next
					return
				}
				break
			}
		}
	}
	if q.count == len(q.waiting) {
		return
	}
	*q.at(q.count) = next
	q.count++
	q.came.Signal()
}

// between0And127 reports whether a message is of an expression pedal on its way.
func between0And127(message midi.Message) bool {
	return message.Status&0xf0 == 0xb0 && message.Data[1] > 0 && message.Data[1] < 127
}

func (q *queue) take() arrival {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	q.busy = false
	for q.count == 0 {
		q.came.Wait()
	}
	next := *q.at(0)
	q.first, q.count, q.busy = (q.first+1)%len(q.waiting), q.count-1, true
	return next
}
