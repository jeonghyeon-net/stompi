package rig

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

// Presets move past each other over the empty places, and the one loaded
// stays loaded.
func TestMovePreset(t *testing.T) {
	ctx, ok := context.Background(), check(t)
	dir := t.TempDir()
	r, _, _ := open(t, dir)
	for _, preset := range []struct {
		place uint32
		name  string
	}{{0, "a"}, {1, "b"}, {4, "c"}, {5, "d"}} {
		ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
		ok(r.Save(ctx, &proto.SaveRequest{Place: preset.place, Name: preset.name}))
	}
	ok(r.Load(ctx, &proto.PresetRequest{Place: 1}))
	ok(r.MovePreset(ctx, &proto.MovePresetRequest{From: 0, To: 4}))
	ok(r.RenamePreset(ctx, &proto.SaveRequest{Place: 5, Name: "e"}))
	r, _, _ = open(t, dir)
	library := r.library.Get()
	if want := []string{"b", "c", "", "", "a", "e"}; !slices.Equal(library.Presets[:6], want) {
		t.Errorf("names %q", library.Presets[:6])
	}
	for place, blocks := range []int{2, 3, 0, 0, 1, 4} {
		if count := len(library.Gear[place].Kinds); count != blocks {
			t.Errorf("place %d has %d blocks", place, count)
		}
	}
	if state := r.state.Get(); state.Preset != 0 || len(state.Chain) != 2 {
		t.Errorf("loaded %v", state)
	}
	ok(r.MovePreset(ctx, &proto.MovePresetRequest{From: 5, To: 0}))
	if names := r.library.Get().Presets[:6]; !slices.Equal(names, []string{"e", "b", "", "", "c", "a"}) || r.state.Get().Preset != 1 {
		t.Errorf("moved back: %q", names)
	}
	if _, err := r.MovePreset(ctx, &proto.MovePresetRequest{From: 0, To: 2}); err == nil {
		t.Error("moved to an empty place")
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

const impulse = "RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x02\x00\x00\x00\xff\x7f"

// A file from the internet keeps where it came from, plays in a preset under
// a new name, and leaves the preset in one piece when it is gone.
func TestFiles(t *testing.T) {
	ctx, ok := context.Background(), check(t)
	dir := t.TempDir()
	r, _, _ := open(t, dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, impulse)
	}))
	defer server.Close()
	f := &proto.File{Folder: "impulses", Name: "a.wav", Source: &proto.Source{Tone: 7, Title: "A cabinet"}}
	if _, err := r.Fetch(ctx, &proto.FetchRequest{File: f, Url: server.URL, Token: "wrong"}); err == nil {
		t.Error("fetched without the right token")
	}
	ok(r.Fetch(ctx, &proto.FetchRequest{File: f, Url: server.URL, Token: "secret"}))
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
	ok(r.Add(ctx, &proto.AddRequest{Kind: "cabinet"}))
	ok(r.Choose(ctx, &proto.ChooseRequest{Id: r.state.Get().Chain[0].Id, File: "a.wav"}))
	ok(r.Save(ctx, &proto.SaveRequest{Place: 3, Name: "Mine"}))
	ok(r.RenameFile(ctx, &proto.RenameFileRequest{File: f, Name: "b.wav"}))
	files := r.library.Get().Files
	if len(files) != 1 || files[0].Name != "b.wav" || files[0].Source.GetTone() != 7 ||
		files[0].Size != uint32(len(impulse)) || !slices.Equal(files[0].Presets, []uint32{3}) {
		t.Errorf("files %v", files)
	}
	if b := r.state.Get().Chain[0]; b.File != "b.wav" {
		t.Errorf("the chain plays %q", b.File)
	}
	ok(r.DeleteFile(ctx, files[0]))
	ok(r.Load(ctx, &proto.PresetRequest{Place: 3}))
	if c := r.state.Get().Chain; len(c) != 2 || c[0].File != "b.wav" {
		t.Errorf("chain %v", c)
	}
}

// A preset may be from before a kind got more knobs.
func TestOldPreset(t *testing.T) {
	r := New(effect.NewEngine(), func() {})
	b := &proto.Block{Id: 1, Kind: "amp", Values: []float32{3}}
	if _, err := r.slot(b); err != nil {
		t.Fatal(err)
	}
	if n := len(effect.Find("amp").Params); len(b.Values) != n || b.Values[0] != 3 {
		t.Errorf("values %v of %d knobs", b.Values, n)
	}
}
