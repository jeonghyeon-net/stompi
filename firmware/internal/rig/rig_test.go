package rig

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	"google.golang.org/protobuf/types/known/emptypb"
)

// card is a folder that stands for the SD card.
type card struct {
	fs.ReadDirFS
	dir string
}

func (c card) WriteFile(name string, b []byte, p fs.FileMode) error {
	return os.WriteFile(filepath.Join(c.dir, name), b, p)
}
func (c card) MkdirAll(name string, p fs.FileMode) error {
	return os.MkdirAll(filepath.Join(c.dir, name), p)
}
func (c card) Remove(name string) error { return os.Remove(filepath.Join(c.dir, name)) }

func open(t *testing.T, dir string) (*Rig, *effect.Engine, *int) {
	t.Helper()
	var files [2]*os.File
	for i := range files {
		f, err := os.OpenFile(filepath.Join(dir, []string{"db", "db2"}[i]), os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		files[i] = f
	}
	db, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	e := effect.NewEngine()
	bypassed := new(int)
	r := New(e, func() { *bypassed++ })
	if err := r.Start(db, card{os.DirFS(dir).(fs.ReadDirFS), dir}); err != nil {
		t.Fatal(err)
	}
	return r, e, bypassed
}

// check returns a function that fails the test on an error of a call.
func check(t *testing.T) func(*emptypb.Empty, error) {
	return func(_ *emptypb.Empty, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// run plays blocks of silence, so that fades end.
func run(e *effect.Engine, blocks int) {
	for range blocks {
		e.Run(make([]int32, 128), func([]float32) {})
	}
}

func TestChain(t *testing.T) {
	ctx, ok := context.Background(), check(t)
	r, e, _ := open(t, t.TempDir())
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level", Place: 0}))
	chain := r.state.Get().Chain
	if len(chain) != 2 || chain[0].Id != 2 || chain[1].Id != 1 {
		t.Fatalf("chain %v", chain)
	}
	ok(r.Set(ctx, &proto.SetRequest{Id: 1, Param: 0, Value: 99}))
	if v := r.state.Get().Chain[1].Values[0]; v != 12 {
		t.Errorf("a knob beyond its range is %v", v)
	}
	ok(r.Move(ctx, &proto.MoveRequest{Id: 2, Place: 5}))
	if r.state.Get().Chain[1].Id != 2 {
		t.Errorf("moved to the end: %v", r.state.Get().Chain)
	}
	go run(e, 100)
	ok(r.Remove(ctx, &proto.BlockRequest{Id: 1}))
	if len(r.state.Get().Chain) != 1 || len(r.slots) != 1 {
		t.Errorf("after Remove: %v", r.state.Get().Chain)
	}
	if _, err := r.Add(ctx, &proto.AddRequest{Kind: "nothing"}); err == nil {
		t.Error("added a kind that is not")
	}
}

func TestPresets(t *testing.T) {
	ctx, ok := context.Background(), check(t)
	dir := t.TempDir()
	r, _, _ := open(t, dir)
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
	ok(r.Set(ctx, &proto.SetRequest{Id: 1, Param: 0, Value: -6}))
	ok(r.SetTempo(ctx, &proto.SetTempoRequest{Tempo: 90}))
	ok(r.Save(ctx, &proto.SaveRequest{Place: 3, Name: "Clean"}))
	if s := r.state.Get(); s.Preset != 3 || s.Changed {
		t.Errorf("after Save: %v", s)
	}
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
	ok(r.Save(ctx, &proto.SaveRequest{Place: 4, Name: "Two"}))

	// a new start loads the last one
	again, _, _ := open(t, dir)
	if s := again.state.Get(); s.Preset != 4 || len(s.Chain) != 2 {
		t.Errorf("after a start: %v", s)
	}
	if names := again.library.Get().Presets; names[3] != "Clean" || names[4] != "Two" {
		t.Errorf("names %q", names[:5])
	}
	again.Receive(midi.Message{Status: 0xc0, Data: [2]byte{3}})
	s := again.state.Get()
	if s.Preset != 3 || len(s.Chain) != 1 || s.Chain[0].Values[0] != -6 || s.Tempo != 90 {
		t.Errorf("after Program Change 3: %v", s)
	}
	ok(again.Delete(ctx, &proto.PresetRequest{Place: 3}))
	if s := again.state.Get(); s.Preset != -1 || again.library.Get().Presets[3] != "" {
		t.Errorf("after Delete: %v", s)
	}
}

func TestTempo(t *testing.T) {
	r, _, bypassed := open(t, t.TempDir())
	start := time.Now()
	for i := range 4 {
		r.tap(start.Add(time.Duration(i) * 500 * time.Millisecond))
	}
	if bpm := r.state.Get().Tempo; bpm != 120 {
		t.Errorf("taps every 0.5 s make %v", bpm)
	}
	r.tap(start.Add(10 * time.Second))
	r.tap(start.Add(10*time.Second + 400*time.Millisecond))
	if bpm := r.state.Get().Tempo; bpm != 150 {
		t.Errorf("taps after a pause make %v", bpm)
	}
	r.tap(start.Add(10*time.Second + 420*time.Millisecond)) // the switch bounced
	r.tap(start.Add(10*time.Second + 800*time.Millisecond))
	r.tap(start.Add(10*time.Second + 1200*time.Millisecond))
	if bpm := r.state.Get().Tempo; bpm != 150 {
		t.Errorf("a bounce makes %v", bpm)
	}
	r.tap(start.Add(10*time.Second + 1700*time.Millisecond)) // a new tempo
	if bpm := r.state.Get().Tempo; bpm != 120 {
		t.Errorf("a beat far from the others makes %v", bpm)
	}
	for i := range 3 {
		r.tap(start.Add(10*time.Second + 1700*time.Millisecond + time.Duration(i+1)*time.Second))
	}
	if bpm := r.state.Get().Tempo; bpm != 60 {
		t.Errorf("slower taps make %v", bpm)
	}
	for i := range 30 {
		r.tick(start.Add(time.Duration(i) * time.Minute / (100 * 24)))
	}
	if bpm := r.state.Get().Tempo; bpm < 99.5 || bpm > 100.5 {
		t.Errorf("MIDI clock at 100 makes %v", bpm)
	}
	r.Receive(midi.Message{Status: 0xb0, Data: [2]byte{80, 127}})
	if *bypassed != 1 {
		t.Error("a footswitch did not switch the bypass")
	}
}
