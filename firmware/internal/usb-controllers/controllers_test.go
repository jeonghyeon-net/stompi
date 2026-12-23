package usb_controllers

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/jeonghyeon-net/go-raspi5/usb"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// record keeps what a rig is told.
type record struct {
	mutex sync.Mutex
	lines []string
}

func (r *record) add(format string, values ...any) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, values...))
}
func (r *record) Present(controller *proto.Controller) { r.add("%s is there", controller.Name) }
func (r *record) Absent(id string)                     { r.add("%s is gone", id) }
func (r *record) Receive(source string, message midi.Message) {
	r.add("%s sends %x", source, message.Status)
}

// port plays messages, fails where one is nil, and is gone at the end.
type port struct {
	messages [][]byte
	gone     chan struct{}
}

func (p *port) Receive() (int, []byte, error) {
	if len(p.messages) == 0 {
		select {
		case <-p.gone:
		default:
			close(p.gone)
		}
		return 0, nil, errors.New("gone")
	}
	next := p.messages[0]
	p.messages = p.messages[1:]
	if next == nil {
		return 0, nil, errors.New("a transfer failed")
	}
	return 0, next, nil
}

// A controller sends on after a failure, and comes again after it was unplugged.
func TestListen(t *testing.T) {
	rig, controller := &record{}, &proto.Controller{Id: "usb 0-1", Name: "Small"}
	for range 2 {
		port := &port{messages: [][]byte{{0xc0, 1}, nil, {0xb0, 20, 127}, {0xf0, 1, 2, 3, 0xf7}, {0xf8}}, gone: make(chan struct{})}
		listen(port, port.gone, controller, rig)
	}
	once := []string{"Small is there", "usb 0-1 sends c0", "usb 0-1 sends b0", "usb 0-1 sends f8", "usb 0-1 is gone"}
	if want := append(slices.Clone(once), once...); !slices.Equal(rig.lines, want) {
		t.Errorf("the rig was told %q", rig.lines)
	}
}

// Failures that come now and then do not add up.
func TestFailuresInBetween(t *testing.T) {
	port := &port{gone: make(chan struct{})}
	for range patience + 1 {
		port.messages = append(port.messages, nil, []byte{0xc0, 1})
	}
	rig := &record{}
	if listen(port, port.gone, &proto.Controller{Id: "usb 0-1"}, rig); len(rig.lines) != patience+3 {
		t.Errorf("the rig was told %d things", len(rig.lines))
	}
}

type broken struct{}

func (broken) Receive() (int, []byte, error) { return 0, nil, errors.New("broken") }

// One that only fails is given up, and others are not waited for.
func TestBroken(t *testing.T) {
	rig := &record{}
	listen(broken{}, nil, &proto.Controller{Id: "usb 1-1", Name: "Broken"}, rig)
	if len(rig.lines) != 2 {
		t.Errorf("the rig was told %q", rig.lines)
	}
	devices := make(chan *usb.Device, 2)
	devices <- &usb.Device{Path: "0-1", Name: "A disk"}
	devices <- &usb.Device{Path: "0-2", Err: errors.New("no power")}
	close(devices)
	if serve(devices, rig); len(rig.lines) != 2 {
		t.Errorf("a disk and a broken device: %q", rig.lines)
	}
}
