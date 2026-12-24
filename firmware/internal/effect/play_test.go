package effect

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

var toPlay = flag.String("play", "", "a folder whose list.json tells which sounds to play through which kinds")

// order is a sound for a kind. Sounds are 32-bit floats, and what comes out has the
// left side and then, of a kind that makes stereo, the right one.
type order struct {
	Kind    string             // none is an empty chain: what the test itself costs
	Knobs   map[string]float32 // the others are at their defaults
	Turned  string             // a knob that goes all its way during the sound
	In, Out string
	Frames  int // a block
}

// TestPlay lets a tool outside measure the kinds. It writes them all into kinds.json.
func TestPlay(t *testing.T) {
	if *toPlay == "" {
		t.Skip("nothing to play")
	}
	type about struct {
		Name, Group, Files string
		Parameters         []Parameter
		Setups             map[string]map[string]float32 // for a knob, where others must stand
		Unheard            []string                      // knobs that these sounds do not show
	}
	var all []about
	for _, kind := range Kinds() {
		now := about{kind.Name, kind.Group, kind.Files, kind.Parameters, map[string]map[string]float32{}, nil}
		for _, parameter := range kind.Parameters {
			if values, ok := setups[kind.Name+"."+parameter.Name]; ok {
				now.Setups[parameter.Name] = values
			}
			if slices.Contains(unheard, kind.Name+" "+parameter.Name) {
				now.Unheard = append(now.Unheard, parameter.Name)
			}
		}
		all = append(all, now)
	}
	data, err := json.Marshal(all)
	check(t, err)
	check(t, os.WriteFile(filepath.Join(*toPlay, "kinds.json"), data, 0o644))
	data, err = os.ReadFile(filepath.Join(*toPlay, "list.json"))
	check(t, err)
	var orders []order
	check(t, json.Unmarshal(data, &orders))
	for _, order := range orders {
		t.Run(order.Out, func(t *testing.T) {
			t.Parallel()
			order.play(t)
		})
	}
}

func (o order) play(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(*toPlay, o.In))
	check(t, err)
	left := make([]float32, len(data)/4)
	_, err = binary.Decode(data, binary.LittleEndian, left)
	check(t, err)
	var chain Chain
	var turn func(at int)
	if o.Kind != "" {
		kind := Find(o.Kind)
		knobs := kind.Defaults()
		for name, value := range o.Knobs {
			knobs[kind.index(name)] = value
		}
		slot := NewSlot(1, kind, kind.New(), true, knobs)
		chain.Slots = []*Slot{slot}
		if o.Turned != "" {
			turned := kind.index(o.Turned)
			turn = func(at int) {
				if parameter := kind.Parameters[turned]; at == 0 {
					slot.Set(turned, parameter.Min)
				} else {
					slot.Move(turned, parameter.Max, time.Duration(len(left))*time.Second/Rate)
				}
			}
		}
	}
	right := make([]float32, len(left))
	if send(&chain, left, right, o.Frames, turn) {
		left = append(left, right...)
	}
	data, err = binary.Append(nil, binary.LittleEndian, left)
	check(t, err)
	check(t, os.WriteFile(filepath.Join(*toPlay, o.Out), data, 0o644))
}

// send plays a sound through a chain that is on, in blocks of some frames, and reports
// whether it is stereo then. Before each block it calls turn, if there is one.
func send(chain *Chain, left, right []float32, frames int, turn func(at int)) (stereo bool) {
	runtime.LockOSThread() // another thread may keep denormals, by which a sound can differ
	defer runtime.UnlockOSThread()
	signal.FlushDenormals() // as the pedal does
	for _, slot := range chain.Slots {
		slot.level = 1
	}
	for at := 0; at < len(left); at += frames {
		if turn != nil {
			turn(at)
		}
		to := min(at+frames, len(left))
		stereo = chain.Process(left[at:to], right[at:to], &Context{Tempo: 120})
	}
	return stereo
}

func check(t *testing.T, err error) {
	if err != nil {
		t.Helper()
		t.Fatal(err)
	}
}
