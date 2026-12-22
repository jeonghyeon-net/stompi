package rig

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// card is a folder that stands for the SD card.
type card struct {
	fs.ReadDirFS
	dir string
}

func (c card) Create(name string) (io.WriteCloser, error) {
	return os.Create(filepath.Join(c.dir, name))
}
func (c card) Rename(from, to string) error {
	return os.Rename(filepath.Join(c.dir, from), filepath.Join(c.dir, to))
}
func (c card) MkdirAll(name string, p fs.FileMode) error {
	return os.MkdirAll(filepath.Join(c.dir, name), p)
}
func (c card) Remove(name string) error { return os.Remove(filepath.Join(c.dir, name)) }

func open(t testing.TB, dir string) (*Rig, *effect.Engine, *int) {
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
	if len(r.state.Get().Chain) != 1 || len(r.chain.Slots) != 1 {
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
	r.later.Write()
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
	r.later.Write()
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

// TestRenamedKinds reads a preset that was saved when kinds had other names.
func TestRenamedKinds(t *testing.T) {
	dir := t.TempDir()
	r, _, _ := open(t, dir)
	preset := &proto.Preset{Name: "old"}
	for old, kind := range renamed {
		if effect.Find(kind) == nil || effect.Find(old) != nil {
			t.Errorf("%q became %q", old, kind)
		}
		preset.Chain = append(preset.Chain, &proto.Block{Id: uint32(len(preset.Chain) + 1), Kind: old})
	}
	preset.Chain = append(preset.Chain, &proto.Block{Id: 99, Kind: "chorus"})
	if err := r.put(map[int]*proto.Preset{3: preset}); err != nil {
		t.Fatal(err)
	}
	r, _, _ = open(t, dir)
	for i, kind := range r.library.Get().Gear[3].Kinds {
		if old := preset.Chain[i].Kind; kind != cmp.Or(renamed[old], old) {
			t.Errorf("%q came out as %q", old, kind)
		}
	}
	if _, err := r.prepare(r.presets[3], func() {}); err != nil {
		t.Error(err)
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
	broken := &proto.File{Folder: "models", Name: "a.nam"}
	if _, err := r.Fetch(ctx, &proto.FetchRequest{File: broken, Url: server.URL, Token: "secret"}); err == nil {
		t.Error("fetched a model that no block can play")
	}
	if left, _ := r.card.ReadDir("models"); len(left) > 0 || len(r.library.Get().Files) > 0 {
		t.Errorf("a broken file left %v", left)
	}
	ok(r.Fetch(ctx, &proto.FetchRequest{File: f, Url: server.URL, Token: "secret"}))
	ok(r.Add(ctx, &proto.AddRequest{Kind: "level"}))
	ok(r.Add(ctx, &proto.AddRequest{Kind: "impulse-response"}))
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

// A download does not run ahead of what the rig reads, which it does slowly while
// the pedal is full.
func TestGently(t *testing.T) {
	const size = 1 << 20
	var sent atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for range size >> 10 {
			n, _ := w.Write(make([]byte, 1<<10))
			sent.Add(int64(n))
		}
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	transport := web.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig
	answer, err := (&http.Client{Transport: transport}).Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	r, _, _ := open(t, t.TempDir())
	r.state.Change(func(n *proto.RigState) { n.Full = 1 })
	start := time.Now()
	const read = 128 << 10
	if _, err := io.CopyN(io.Discard, gently{answer.Body, r}, read); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); answer.ProtoMajor != 2 || took < 350*time.Millisecond || sent.Load() > 2*read {
		t.Errorf("%s: read %d KB in %v while %d came", answer.Proto, read>>10, took, sent.Load()>>10)
	}
}

// A preset may be from before a kind got more knobs.
func TestOldPreset(t *testing.T) {
	r := New(effect.NewEngine(), func() {})
	b := &proto.Block{Id: 1, Kind: "neural-amp-modeler", Values: []float32{3}}
	if _, err := r.slot(b); err != nil {
		t.Fatal(err)
	}
	if n := len(effect.Find("neural-amp-modeler").Params); len(b.Values) != n || b.Values[0] != 3 {
		t.Errorf("values %v of %d knobs", b.Values, n)
	}
}

// The presets beside the one that plays are ready, as they are now.
func TestAhead(t *testing.T) {
	background, ok := context.Background(), check(t)
	r, _, _ := open(t, t.TempDir())
	ok(r.Add(background, &proto.AddRequest{Kind: "level"}))
	for _, place := range []uint32{0, 1, 2, 5, 127} {
		ok(r.Save(background, &proto.SaveRequest{Place: place, Name: "Some"}))
	}
	load := func(place int) {
		t.Helper()
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := r.load(place); err != nil {
			t.Fatal(err)
		}
	}
	load(1)
	r.lookAhead()
	next := r.ahead[2]
	if len(r.ahead) != 2 || r.ahead[0] == nil || next == nil {
		t.Fatalf("beside 1, ready are %v", r.ahead)
	}
	if load(2); r.chain != next.chain || r.ahead[2] != nil {
		t.Error("the chain that was ready does not play, or would once more")
	}
	load(0)
	r.lookAhead()
	if len(r.ahead) != 2 || r.ahead[127] == nil || r.ahead[1] == nil {
		t.Errorf("beside 0, ready are %v", r.ahead)
	}
	r.replace(&proto.File{Folder: "models", Name: "a.nam"}, &proto.File{Folder: "models", Name: "a.nam"})
	if len(r.ahead) != 2 {
		t.Error("another file is no reason to prepare again")
	}
	old := r.ahead[1]
	ok(r.Set(background, &proto.SetRequest{Id: 1, Param: 0, Value: 3}))
	ok(r.Save(background, &proto.SaveRequest{Place: 1, Name: "Changed"}))
	if load(1); r.chain == old.chain || r.state.Get().Chain[0].Values[0] != 3 {
		t.Error("a preset plays as it was before it was saved")
	}
}

// What the app puts together from the changes is the library.
func TestDifference(t *testing.T) {
	library := func(presets map[int]string, files ...*proto.File) *proto.Library {
		all := &proto.Library{Presets: make([]string, places), Files: files}
		for place := range places {
			all.Gear = append(all.Gear, &proto.Gear{})
			if name := presets[place]; name != "" {
				all.Presets[place], all.Gear[place].Kinds = name, []string{"level"}
			}
		}
		return all
	}
	before := library(map[int]string{0: "One", 1: "Two", 3: "Four"},
		&proto.File{Folder: "models", Name: "a"}, &proto.File{Folder: "models", Name: "b", Size: 1}, &proto.File{Folder: "models", Name: "c"})
	now := library(map[int]string{0: "One", 2: "Three", 3: "Four"},
		&proto.File{Folder: "models", Name: "a"}, &proto.File{Folder: "models", Name: "b", Size: 2}, &proto.File{Folder: "models", Name: "d"})
	now.Gear[3].Kinds = []string{"graphic-equalizer"}
	change := difference(before, now)
	if len(change.Presets) != 3 || change.Presets[1].Name != "" || change.Presets[2].Name != "Three" || change.Presets[3].Gear.Kinds[0] != "graphic-equalizer" ||
		len(change.Files) != 2 || change.Files[0].Name != "b" || change.Files[1].Name != "d" ||
		len(change.Gone) != 1 || change.Gone[0].Name != "c" {
		t.Errorf("changes %v", change)
	}
	if whole := difference(&proto.Library{}, now); len(whole.Presets) != 3 || len(whole.Files) != 3 {
		t.Errorf("from nothing %v", whole)
	}
}

// A chain that is too much is refused, and the one before plays on.
func TestFull(t *testing.T) {
	ctx, ok := context.Background(), check(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	model, err := os.ReadFile("../neural-amp-modeler/testdata/core_example_A2.nam")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "models", "a.nam"), model, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	r, _, _ := open(t, dir)
	amp := &proto.AddRequest{Kind: "neural-amp-modeler", File: "a.nam", Place: 99}
	refused := func(_ *emptypb.Empty, err error) {
		t.Helper()
		if err == nil {
			t.Error("not refused")
		}
	}
	amps := 0
	for err == nil {
		if _, err = r.Add(ctx, amp); err == nil {
			amps++
		}
	}
	state := r.state.Get()
	if amps < 12 || amps > 15 || len(state.Chain) != amps || len(r.chain.Slots) != amps || state.Full < 0.9 || state.Full > 1 {
		t.Fatalf("%d amps, full %v: %v", amps, state.Full, err)
	}
	ok(r.Save(ctx, &proto.SaveRequest{Place: 1, Name: "Full"}))
	ok(r.Load(ctx, &proto.PresetRequest{Place: 1}))
	for _, block := range r.state.Get().Chain[amps/2:] {
		ok(r.Remove(ctx, &proto.BlockRequest{Id: block.Id}))
	}
	half := r.state.Get().Full
	ok(r.Add(ctx, &proto.AddRequest{Kind: "ping-pong", Place: 99}))
	stereo := r.state.Get().Chain[amps/2].Id
	ok(r.Add(ctx, amp)) // the twin of which leaves no room for those of the others
	refused(r.Move(ctx, &proto.MoveRequest{Id: stereo, Place: 0}))
	if now := r.state.Get(); now.Chain[amps/2].Id != stereo || now.Full <= half {
		t.Errorf("chain %v", now)
	}

	// the size of a model counts, also when it is chosen by the knob
	small := r.state.Get().Chain[0].Id
	before := r.state.Get().Full
	ok(r.Set(ctx, &proto.SetRequest{Id: small, Param: 3, Value: 1}))
	if now := r.state.Get().Full; now >= before {
		t.Errorf("full %v with a smaller model, %v before", now, before)
	}
	r.presets[2] = protobuf.CloneOf(r.presets[1])
	for range 3 {
		r.presets[2].Chain = append(r.presets[2].Chain, r.presets[2].Chain[0])
	}
	chain := r.chain
	refused(r.Load(ctx, &proto.PresetRequest{Place: 2}))
	if r.chain != chain {
		t.Error("the chain changed")
	}
}

func TestLate(t *testing.T) {
	r, _, _ := open(t, t.TempDir())
	if r.judge(true); !r.state.Get().Late {
		t.Error("not told")
	}
	if r.judge(false); r.state.Get().Late {
		t.Error("told for ever")
	}
}

// BenchmarkLoad is a step to a preset with a model of an amp: one that is ready,
// one whose files were played before, and one that comes from the card.
func BenchmarkLoad(b *testing.B) {
	model, err := os.ReadFile("../neural-amp-modeler/testdata/a1_standard.nam")
	if err != nil {
		b.Fatal(err)
	}
	background, dir := context.Background(), b.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(dir, "models"), 0o755), os.WriteFile(filepath.Join(dir, "models", "a.nam"), model, 0o644)); err != nil {
		b.Fatal(err)
	}
	r, _, _ := open(b, dir)
	for _, request := range []*proto.AddRequest{{Kind: "overdrive"}, {Kind: "neural-amp-modeler", File: "a.nam"}, {Kind: "delay"}, {Kind: "reverb"}} {
		request.Place = most
		if _, err := r.Add(background, request); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := r.Save(background, &proto.SaveRequest{Place: 1, Name: "One"}); err != nil {
		b.Fatal(err)
	}
	for name, before := range map[string]func(){
		"ready": func() { r.ahead[1], _ = r.prepare(r.presets[1], runtime.Gosched) },
		"known": func() { clear(r.ahead) },
		"new":   func() { clear(r.ahead); r.shelf.files = nil },
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				before()
				b.StartTimer()
				if err := r.load(1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
