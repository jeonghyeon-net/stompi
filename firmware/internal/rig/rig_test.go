package rig

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// card is a folder that stands for the SD card.
type card struct {
	fs.ReadDirFS
	folder string
	free   int64
}

func (c card) Create(name string) (io.WriteCloser, error) {
	file, err := os.Create(filepath.Join(c.folder, name))
	return &small{file, c.free - spare/2}, err
}

// small is a file on a card that is full after some bytes, before it says so.
type small struct {
	io.WriteCloser
	free int64
}

func (s *small) Write(data []byte) (int, error) {
	if s.free -= int64(len(data)); s.free < 0 {
		return 0, errors.New("write models/a.nam: no space")
	}
	return s.WriteCloser.Write(data)
}
func (c card) Rename(from, to string) error {
	return os.Rename(filepath.Join(c.folder, from), filepath.Join(c.folder, to))
}
func (c card) MkdirAll(name string, mode fs.FileMode) error {
	return os.MkdirAll(filepath.Join(c.folder, name), mode)
}
func (c card) Remove(name string) error { return os.Remove(filepath.Join(c.folder, name)) }

func (c card) Space() (free, total int64, err error) { return c.free, 1 << 30, nil }

func cardIn(folder string, free int64) card {
	return card{os.DirFS(folder).(fs.ReadDirFS), folder, free}
}

// pedal stands for the bypass and the tuner, and counts how often the bypass was switched.
type pedal struct {
	bypassed, tuning bool
	switched         int
}

func (p *pedal) Bypass(on bool) { p.bypassed, p.switched = on, p.switched+1 }
func (p *pedal) Bypassed() bool { return p.bypassed }
func (p *pedal) Tune(on bool)   { p.tuning = on }

func open(t testing.TB, folder string) (*Rig, *effect.Engine, *pedal) {
	t.Helper()
	var files [2]*os.File
	for i := range files {
		file, err := os.OpenFile(filepath.Join(folder, []string{"first", "second"}[i]), os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		files[i] = file
	}
	database, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	engine := effect.NewEngine()
	pedal := &pedal{}
	rig := New(engine, pedal)
	if err := rig.Start(database, cardIn(folder, 1<<30)); err != nil {
		t.Fatal(err)
	}
	return rig, engine, pedal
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
func run(engine *effect.Engine, blocks int) {
	for range blocks {
		engine.Run(make([]int32, 128), func([]float32) {})
	}
}

func TestChain(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := open(t, t.TempDir())
	ok(rig.Add(context, &proto.AddRequest{Kind: "level"}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "level", Place: 0}))
	chain := rig.state.Get().Chain
	if len(chain) != 2 || chain[0].Id != 2 || chain[1].Id != 1 {
		t.Fatalf("chain %v", chain)
	}
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Param: 0, Value: 99}))
	if v := rig.state.Get().Chain[1].Values[0]; v != 12 {
		t.Errorf("a knob beyond its range is %v", v)
	}
	ok(rig.Move(context, &proto.MoveRequest{Id: 2, Place: 5}))
	if rig.state.Get().Chain[1].Id != 2 {
		t.Errorf("moved to the end: %v", rig.state.Get().Chain)
	}
	go run(engine, 100)
	ok(rig.Remove(context, &proto.BlockRequest{Id: 1}))
	if len(rig.state.Get().Chain) != 1 || len(rig.chain.Slots) != 1 {
		t.Errorf("after Remove: %v", rig.state.Get().Chain)
	}
	if _, err := rig.Add(context, &proto.AddRequest{Kind: "nothing"}); err == nil {
		t.Error("added a kind that is not")
	}
}

func TestPresets(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	ok(rig.Add(context, &proto.AddRequest{Kind: "level"}))
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Param: 0, Value: -6}))
	ok(rig.SetTempo(context, &proto.SetTempoRequest{Tempo: 90}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 3, Name: "Clean"}))
	if state := rig.state.Get(); state.Preset != 3 || state.Changed {
		t.Errorf("after Save: %v", state)
	}
	ok(rig.Add(context, &proto.AddRequest{Kind: "level"}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 4, Name: "Two"}))

	// a new start loads the last one
	rig.later.Write()
	again, _, _ := open(t, folder)
	if state := again.state.Get(); state.Preset != 4 || len(state.Chain) != 2 {
		t.Errorf("after a start: %v", state)
	}
	if names := again.library.Get().Presets; names[3] != "Clean" || names[4] != "Two" {
		t.Errorf("names %q", names[:5])
	}
	again.obey(message(0xc0, 3))
	state := again.state.Get()
	if state.Preset != 3 || len(state.Chain) != 1 || state.Chain[0].Values[0] != -6 || state.Tempo != 90 {
		t.Errorf("after Program Change 3: %v", state)
	}
	ok(again.Delete(context, &proto.PresetRequest{Place: 3}))
	if state := again.state.Get(); state.Preset != -1 || again.library.Get().Presets[3] != "" {
		t.Errorf("after Delete: %v", state)
	}
}

// Presets move past each other over the empty places, and the one loaded
// stays loaded.
func TestMovePreset(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	for _, preset := range []struct {
		place uint32
		name  string
	}{{0, "a"}, {1, "b"}, {4, "c"}, {5, "d"}} {
		ok(rig.Add(context, &proto.AddRequest{Kind: "level"}))
		ok(rig.Save(context, &proto.SaveRequest{Place: preset.place, Name: preset.name}))
	}
	ok(rig.Load(context, &proto.PresetRequest{Place: 1}))
	ok(rig.MovePreset(context, &proto.MovePresetRequest{From: 0, To: 4}))
	ok(rig.RenamePreset(context, &proto.SaveRequest{Place: 5, Name: "e"}))
	rig.later.Write()
	rig, _, _ = open(t, folder)
	library := rig.library.Get()
	if want := []string{"b", "c", "", "", "a", "e"}; !slices.Equal(library.Presets[:6], want) {
		t.Errorf("names %q", library.Presets[:6])
	}
	for place, blocks := range []int{2, 3, 0, 0, 1, 4} {
		if count := len(library.Gear[place].Kinds); count != blocks {
			t.Errorf("place %d has %d blocks", place, count)
		}
	}
	if state := rig.state.Get(); state.Preset != 0 || len(state.Chain) != 2 {
		t.Errorf("loaded %v", state)
	}
	ok(rig.MovePreset(context, &proto.MovePresetRequest{From: 5, To: 0}))
	if names := rig.library.Get().Presets[:6]; !slices.Equal(names, []string{"e", "b", "", "", "c", "a"}) || rig.state.Get().Preset != 1 {
		t.Errorf("moved back: %q", names)
	}
	if _, err := rig.MovePreset(context, &proto.MovePresetRequest{From: 0, To: 2}); err == nil {
		t.Error("moved to an empty place")
	}
}

// TestRenamedKinds reads a preset that was saved when kinds had other names.
func TestRenamedKinds(t *testing.T) {
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	preset := &proto.Preset{Name: "old"}
	for old, kind := range renamed {
		if effect.Find(kind) == nil || effect.Find(old) != nil {
			t.Errorf("%q became %q", old, kind)
		}
		preset.Chain = append(preset.Chain, &proto.Block{Id: uint32(len(preset.Chain) + 1), Kind: old})
	}
	preset.Chain = append(preset.Chain, &proto.Block{Id: 99, Kind: "chorus"})
	if err := rig.put(map[int]*proto.Preset{3: preset}); err != nil {
		t.Fatal(err)
	}
	rig, _, _ = open(t, folder)
	for i, kind := range rig.library.Get().Gear[3].Kinds {
		if old := preset.Chain[i].Kind; kind != cmp.Or(renamed[old], old) {
			t.Errorf("%q came out as %q", old, kind)
		}
	}
	if _, err := rig.prepare(rig.presets[3], bearable); err != nil {
		t.Error(err)
	}
}

func TestTempo(t *testing.T) {
	rig, _, _ := open(t, t.TempDir())
	start := time.Now()
	for i := range 4 {
		rig.tap(start.Add(time.Duration(i) * 500 * time.Millisecond))
	}
	if tempo := rig.state.Get().Tempo; tempo != 120 {
		t.Errorf("taps every 0.5 s make %v", tempo)
	}
	rig.tap(start.Add(10 * time.Second))
	rig.tap(start.Add(10*time.Second + 400*time.Millisecond))
	if tempo := rig.state.Get().Tempo; tempo != 150 {
		t.Errorf("taps after a pause make %v", tempo)
	}
	rig.tap(start.Add(10*time.Second + 420*time.Millisecond)) // the switch bounced
	rig.tap(start.Add(10*time.Second + 800*time.Millisecond))
	rig.tap(start.Add(10*time.Second + 1200*time.Millisecond))
	if tempo := rig.state.Get().Tempo; tempo != 150 {
		t.Errorf("a bounce makes %v", tempo)
	}
	rig.tap(start.Add(10*time.Second + 1700*time.Millisecond)) // a new tempo
	if tempo := rig.state.Get().Tempo; tempo != 120 {
		t.Errorf("a beat far from the others makes %v", tempo)
	}
	for i := range 3 {
		rig.tap(start.Add(10*time.Second + 1700*time.Millisecond + time.Duration(i+1)*time.Second))
	}
	if tempo := rig.state.Get().Tempo; tempo != 60 {
		t.Errorf("slower taps make %v", tempo)
	}
	if _, err := rig.SetTempo(context.Background(), &proto.SetTempoRequest{Tempo: float32(math.NaN())}); err == nil {
		t.Error("took a tempo that is not a number")
	}
}

// A clock that comes in the packets of Bluetooth is as steady as one over a cable, and a
// preset neither stops it nor counts as changed by it.
func TestClock(t *testing.T) {
	rig, _, _ := board(t, "delay")
	check(t)(rig.Save(context.Background(), &proto.SaveRequest{Name: "Delay"}))
	at := time.Now().Add(-time.Minute)
	beats := func(tempo float64, count int) (low, high float32) {
		low, high = 1000, 0
		began := at
		for i := range count * 24 {
			at = began.Add(time.Duration(float64(i) * float64(time.Minute) / tempo / 24))
			const packet = 15 * time.Millisecond
			late := at.Truncate(packet).Add(packet)
			rig.tick("one", late)
			rig.tick("two", late.Add(time.Millisecond)) // the same clock by another way
			if i > 5*24 {
				low, high = min(low, rig.state.Get().Tempo), max(high, rig.state.Get().Tempo)
			}
		}
		at = at.Add(time.Duration(float64(time.Minute) / tempo / 24))
		return low, high
	}
	for _, tempo := range []float64{120, 97.3, 174, 45, 280} {
		if low, high := beats(tempo, 40); math.Abs(float64(low)-tempo) > 0.005*tempo || math.Abs(float64(high)-tempo) > 0.005*tempo {
			t.Errorf("a clock of %v makes %v to %v", tempo, low, high)
		}
	}
	beats(100, int(time.Until(at).Minutes()*100)+1) // up to now
	check(t)(rig.Load(context.Background(), &proto.PresetRequest{}))
	if state := rig.state.Get(); state.Changed || math.Abs(float64(state.Tempo)-100) > 0.5 {
		t.Errorf("a preset under a clock of 100 has %v, changed %v", state.Tempo, state.Changed)
	}
}

const impulse = "RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x02\x00\x00\x00\xff\x7f"

// A file from the internet keeps where it came from, plays in a preset under
// a new name, and leaves the preset in one piece when it is gone.
func TestFiles(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(writer, impulse)
	}))
	defer server.Close()
	file := &proto.File{Folder: "impulses", Name: "a.wav", Source: &proto.Source{Tone: 7, Title: "A cabinet"}}
	if _, err := rig.Fetch(context, &proto.FetchRequest{File: file, Url: server.URL, Token: "wrong"}); err == nil {
		t.Error("fetched without the right token")
	}
	broken := &proto.File{Folder: "models", Name: "a.nam"}
	if _, err := rig.Fetch(context, &proto.FetchRequest{File: broken, Url: server.URL, Token: "secret"}); err == nil {
		t.Error("fetched a model that no block can play")
	}
	if left, _ := rig.card.ReadDir("models"); len(left) > 0 || len(rig.library.Get().Files) > 0 {
		t.Errorf("a broken file left %v", left)
	}
	ok(rig.Fetch(context, &proto.FetchRequest{File: file, Url: server.URL, Token: "secret"}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "level"}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "impulse-response"}))
	ok(rig.Choose(context, &proto.ChooseRequest{Id: rig.state.Get().Chain[0].Id, File: "a.wav"}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 3, Name: "Mine"}))
	ok(rig.Move(context, &proto.MoveRequest{Id: 1, Place: 0}))
	ok(rig.Load(context, &proto.PresetRequest{Place: 3})) // over a board that was not saved
	ok(rig.RenameFile(context, &proto.RenameFileRequest{File: file, Name: "b.wav"}))
	files := rig.library.Get().Files
	if len(files) != 1 || files[0].Name != "b.wav" || files[0].Source.GetTone() != 7 ||
		files[0].Size != uint32(len(impulse)) || !slices.Equal(files[0].Presets, []uint32{3}) {
		t.Errorf("files %v", files)
	}
	if block := rig.state.Get().Chain[0]; block.File != "b.wav" {
		t.Errorf("the chain plays %q", block.File)
	}
	ok(rig.RenameFile(context, &proto.RenameFileRequest{File: files[0], Name: "B.wav"})) // the same name for the card
	files = rig.library.Get().Files
	if data, err := rig.shelf.read("impulses/B.wav"); len(files) != 1 || files[0].Source.GetTone() != 7 || string(data) != impulse || err != nil {
		t.Errorf("files %v: %v", files, err)
	}
	ok(rig.RenameFile(context, &proto.RenameFileRequest{File: files[0], Name: "b.wav"}))
	files = rig.library.Get().Files
	ok(rig.DeleteFile(context, files[0]))
	ok(rig.Load(context, &proto.PresetRequest{Place: 3}))
	if chain := rig.state.Get().Chain; len(chain) != 2 || chain[0].File != "b.wav" {
		t.Errorf("chain %v", chain)
	}
	ok(rig.Recover(context, nil))
	if chain := rig.state.Get().Chain; chain[0].Kind != "level" || chain[1].File != "b.wav" {
		t.Errorf("the board that was not saved is %v", chain)
	}
}

// A download that ends in the middle leaves nothing, and says so in words. The same file
// may come several times at once.
func TestBrokenOff(t *testing.T) {
	rig, _, _ := open(t, t.TempDir())
	var broken atomic.Bool
	var rest atomic.Int64 // in the middle
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Length", strconv.Itoa(len(impulse)))
		if broken.Load() {
			_, _ = io.WriteString(writer, impulse[:20])
			return
		}
		_, _ = io.WriteString(writer, impulse[:20])
		_ = http.NewResponseController(writer).Flush()
		select {
		case <-time.After(time.Duration(rest.Load())):
			_, _ = io.WriteString(writer, impulse[20:])
		case <-request.Context().Done():
		}
	}))
	defer server.Close()
	fetch := func() error {
		_, err := rig.Fetch(context.Background(), &proto.FetchRequest{File: &proto.File{Folder: "impulses", Name: "a.wav"}, Url: server.URL})
		return err
	}
	broken.Store(true)
	if err := fetch(); err == nil || !strings.Contains(err.Error(), "broke off") {
		t.Error(err)
	}
	broken.Store(false)
	defer func(before time.Duration) { standstill = before }(standstill)
	standstill = 300 * time.Millisecond
	rest.Store(int64(time.Minute))
	if err := fetch(); err == nil || !strings.Contains(err.Error(), "broke off") {
		t.Error(err)
	}
	standstill = time.Minute
	rest.Store(int64(20 * time.Millisecond))
	var all sync.WaitGroup
	for range 5 {
		all.Go(func() {
			if err := fetch(); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if left, _ := rig.card.ReadDir("impulses"); len(left) != 1 || len(rig.library.Get().Files) != 1 {
		t.Errorf("left %v", left)
	}
}

// No status of the web comes to the player. The app asks again by itself for what only
// needs another token or some time, which the firewall of TONE3000 says with a 403 too.
func TestRefusals(t *testing.T) {
	rig, _, _ := open(t, t.TempDir())
	for _, test := range []struct {
		status   int
		firewall string
		code     connect.Code
	}{
		{status: 401, code: connect.CodePermissionDenied},
		{status: 403, code: connect.CodeFailedPrecondition},
		{status: 403, firewall: "deny", code: connect.CodeResourceExhausted},
		{status: 404, code: connect.CodeFailedPrecondition},
		{status: 410, code: connect.CodeFailedPrecondition},
		{status: 429, code: connect.CodeResourceExhausted},
		{status: 503, code: connect.CodeFailedPrecondition},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			if test.firewall != "" {
				writer.Header().Set("X-Vercel-Mitigated", test.firewall)
			}
			http.Error(writer, "Forbidden", test.status)
		}))
		_, err := rig.Fetch(context.Background(), &proto.FetchRequest{File: &proto.File{Folder: "models", Name: "a.nam"}, Url: server.URL})
		server.Close()
		if err == nil || connect.CodeOf(err) != test.code || strings.Contains(err.Error(), "Forbidden") {
			t.Errorf("%d %s: %v", test.status, test.firewall, err)
		}
	}
}

// What the board plays is what the card has: after a file came again, and once it is gone.
func TestReload(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := open(t, t.TempDir())
	var body atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, body.Load().(string))
	}))
	defer server.Close()
	fetch := func(content string) {
		t.Helper()
		body.Store(content)
		ok(rig.Fetch(context, &proto.FetchRequest{File: &proto.File{Folder: "impulses", Name: "a.wav"}, Url: server.URL}))
	}
	// loudness is that of the highest tone there is, which two samples of the same height take away
	loudness := func() (sum float64) {
		for range 400 {
			frames := make([]int32, 128)
			for i := range 64 {
				frames[2*i] = 1 << 26 * int32(i%2*2-1)
			}
			engine.Run(frames, func([]float32) {})
			sum = 0
			for _, value := range frames {
				sum += math.Abs(float64(value))
			}
		}
		return sum
	}
	ok(rig.Add(context, &proto.AddRequest{Kind: "impulse-response", File: "a.wav"}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "Mine"}))
	missing := loudness()
	fetch(impulse)
	came := loudness()
	fetch(strings.Replace(impulse, "data\x02", "data\x04", 1) + "\xff\x7f")
	again := loudness()
	ok(rig.DeleteFile(context, rig.library.Get().Files[0]))
	if gone := loudness(); missing == 0 || came == 0 || again > came/100 || gone != missing {
		t.Errorf("as loud as %.3g without the file, %.3g with it, %.3g with another one, %.3g once it is gone", missing, came, again, gone)
	}
	if state := rig.state.Get(); state.Changed || state.Chain[0].Id != 1 {
		t.Errorf("the board became another one: %v", state)
	}
}

// A download does not run ahead of what the rig reads, which it does slowly while
// the pedal is full.
func TestGently(t *testing.T) {
	const size = 1 << 20
	var sent atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		for range size >> 10 {
			n, _ := writer.Write(make([]byte, 1<<10))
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
	rig, _, _ := open(t, t.TempDir())
	rig.state.Change(func(state *proto.RigState) { state.Full = 1 })
	start := time.Now()
	const read = 128 << 10
	if _, err := io.CopyN(io.Discard, gently{answer.Body, rig, time.NewTimer(standstill)}, read); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); answer.ProtoMajor != 2 || took < 350*time.Millisecond || sent.Load() > 2*read {
		t.Errorf("%s: read %d KB in %v while %d came", answer.Proto, read>>10, took, sent.Load()>>10)
	}
}

// A full card says so, and the rig finds its files on another one.
func TestChangeCard(t *testing.T) {
	context := context.Background()
	rig, _, _ := open(t, t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(writer, impulse) }))
	defer server.Close()
	fetch := &proto.FetchRequest{File: &proto.File{Folder: "impulses", Name: "a.wav"}, Url: server.URL}
	for _, free := range []int64{0, spare/2 + int64(len(impulse))/2, spare + int64(len(impulse)) - 1, spare + int64(len(impulse))} {
		folder := t.TempDir()
		check(t)(nil, os.MkdirAll(filepath.Join(folder, "models"), 0o755))
		check(t)(nil, os.WriteFile(filepath.Join(folder, "models", "old.nam"), nil, 0o644))
		check(t)(nil, rig.ChangeCard(func(use func(Card)) error { use(cardIn(folder, free)); return nil }))
		_, err := rig.Fetch(context, fetch)
		if fits := free == spare+int64(len(impulse)); (err == nil) != fits || !fits && !strings.Contains(err.Error(), "full") {
			t.Errorf("%d bytes on %d: %v", len(impulse), free, err)
		}
		files := rig.library.Get().Files
		left, _ := rig.card.ReadDir("impulses")
		if fetched := int(max(0, free-spare)) / len(impulse); len(files) != 1+fetched || files[fetched].Name != "old.nam" || len(left) != fetched {
			t.Errorf("%d bytes free: files %v and on the card %v", free, files, left)
		}
	}
}

// A preset may be from before a kind got more knobs.
func TestOldPreset(t *testing.T) {
	rig := New(effect.NewEngine(), &pedal{})
	block := &proto.Block{Id: 1, Kind: "neural-amp-modeler", Values: []float32{3}}
	if _, err := rig.slot(block, false); err != nil {
		t.Fatal(err)
	}
	if n := len(effect.Find("neural-amp-modeler").Parameters); len(block.Values) != n || block.Values[0] != 3 {
		t.Errorf("values %v of %d knobs", block.Values, n)
	}
}

// The presets beside the one that plays are ready, as they are now.
func TestAhead(t *testing.T) {
	background, ok := context.Background(), check(t)
	rig, _, _ := open(t, t.TempDir())
	ok(rig.Add(background, &proto.AddRequest{Kind: "level"}))
	for _, place := range []uint32{0, 1, 2, 5, 127} {
		ok(rig.Save(background, &proto.SaveRequest{Place: place, Name: "Some"}))
	}
	load := func(place int) {
		t.Helper()
		rig.mu.Lock()
		defer rig.mu.Unlock()
		if err := rig.load(place); err != nil {
			t.Fatal(err)
		}
	}
	load(1)
	rig.lookAhead()
	next := rig.ahead[2]
	if len(rig.ahead) != 2 || rig.ahead[0] == nil || next == nil {
		t.Fatalf("beside 1, ready are %v", rig.ahead)
	}
	if load(2); rig.chain != next.chain || rig.ahead[2] != nil {
		t.Error("the chain that was ready does not play, or would once more")
	}
	load(0)
	rig.lookAhead()
	if len(rig.ahead) != 3 || rig.ahead[127] == nil || rig.ahead[1] == nil || rig.ahead[2] == nil { // which has a switch
		t.Errorf("beside 0, ready are %v", rig.ahead)
	}
	rig.replace(&proto.File{Folder: "models", Name: "a.nam"}, &proto.File{Folder: "models", Name: "a.nam"})
	if len(rig.ahead) != 3 {
		t.Error("another file is no reason to prepare again")
	}
	old := rig.ahead[1]
	ok(rig.Set(background, &proto.SetRequest{Id: 1, Param: 0, Value: 3}))
	ok(rig.Save(background, &proto.SaveRequest{Place: 1, Name: "Changed"}))
	if load(1); rig.chain == old.chain || rig.state.Get().Chain[0].Values[0] != 3 {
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

// The longest chain, of light blocks, plays, and comes back from a preset.
func TestLongest(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, engine, _ := open(t, folder)
	kinds := []string{"boost", "tilt", "level", "ping-pong", "graphic-equalizer", "tremolo", "noise-gate", "exciter"}
	for i := range most {
		ok(rig.Add(context, &proto.AddRequest{Kind: kinds[i%len(kinds)], Place: most}))
	}
	if _, err := rig.Add(context, &proto.AddRequest{Kind: "level"}); err == nil {
		t.Error("one more is not refused")
	}
	sounds := func(engine *effect.Engine) {
		t.Helper()
		loudest := int32(0)
		for n := range 2000 {
			frames := make([]int32, 2*effect.Frames)
			for i := range effect.Frames {
				frames[2*i] = int32((n*effect.Frames+i)%200-100) << 21
			}
			engine.Run(frames, func([]float32) {})
			loudest = max(loudest, slices.Max(frames))
		}
		if loudest < 1<<24 || engine.Faults() > 0 {
			t.Errorf("the loudest is %d, with %d faults", loudest, engine.Faults())
		}
	}
	sounds(engine)
	ok(rig.Save(context, &proto.SaveRequest{Place: 9, Name: "Longest"}))
	before := rig.state.Get()
	t.Logf("%.2f full, %d bytes", before.Full, protobuf.Size(before))
	rig.later.Write()
	again, engine, _ := open(t, folder)
	if state := again.state.Get(); state.Preset != 9 || !slices.EqualFunc(state.Chain, before.Chain, func(one, other *proto.Block) bool { return protobuf.Equal(one, other) }) {
		t.Errorf("after a start: %v", state)
	}
	sounds(engine)
}

// A chain that is too much is refused, and the one before plays on.
func TestFull(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	model, err := os.ReadFile("../neural-amp-modeler/testdata/core_example_A2.nam")
	if err == nil {
		err = os.WriteFile(filepath.Join(folder, "models", "a.nam"), model, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	rig, _, _ := open(t, folder)
	amplifier := &proto.AddRequest{Kind: "neural-amp-modeler", File: "a.nam", Place: 99}
	refused := func(_ *emptypb.Empty, err error) {
		t.Helper()
		if err == nil {
			t.Error("not refused")
		}
	}
	amplifiers := 0
	for err == nil {
		if _, err = rig.Add(context, amplifier); err == nil {
			amplifiers++
		}
	}
	state := rig.state.Get()
	if amplifiers < 12 || amplifiers > 15 || len(state.Chain) != amplifiers || len(rig.chain.Slots) != amplifiers || state.Full < 0.9 || state.Full > 1 {
		t.Fatalf("%d amps, full %v: %v", amplifiers, state.Full, err)
	}
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "Full"}))
	ok(rig.Load(context, &proto.PresetRequest{Place: 1}))
	for _, block := range rig.state.Get().Chain[amplifiers/2:] {
		ok(rig.Remove(context, &proto.BlockRequest{Id: block.Id}))
	}
	half := rig.state.Get().Full
	ok(rig.Add(context, &proto.AddRequest{Kind: "ping-pong", Place: 99}))
	stereo := rig.state.Get().Chain[amplifiers/2].Id
	ok(rig.Add(context, amplifier)) // the twin of which leaves no room for those of the others
	refused(rig.Move(context, &proto.MoveRequest{Id: stereo, Place: 0}))
	if now := rig.state.Get(); now.Chain[amplifiers/2].Id != stereo || now.Full <= half {
		t.Errorf("chain %v", now)
	}

	// the size of a model counts, also when it is chosen by the knob
	small := rig.state.Get().Chain[0].Id
	before := rig.state.Get().Full
	ok(rig.Set(context, &proto.SetRequest{Id: small, Param: 3, Value: 1}))
	if now := rig.state.Get().Full; now >= before {
		t.Errorf("full %v with a smaller model, %v before", now, before)
	}
	rig.presets[2] = protobuf.CloneOf(rig.presets[1])
	for range 3 {
		rig.presets[2].Chain = append(rig.presets[2].Chain, rig.presets[2].Chain[0])
	}
	chain := rig.chain
	refused(rig.Load(context, &proto.PresetRequest{Place: 2}))
	if rig.chain != chain {
		t.Error("the chain changed")
	}
}

func TestLate(t *testing.T) {
	rig, _, _ := open(t, t.TempDir())
	if rig.judge(true); !rig.state.Get().Late {
		t.Error("not told")
	}
	if rig.judge(false); rig.state.Get().Late {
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
	background, folder := context.Background(), b.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(folder, "models"), 0o755), os.WriteFile(filepath.Join(folder, "models", "a.nam"), model, 0o644)); err != nil {
		b.Fatal(err)
	}
	rig, _, _ := open(b, folder)
	for _, request := range []*proto.AddRequest{{Kind: "overdrive"}, {Kind: "neural-amp-modeler", File: "a.nam"}, {Kind: "delay"}, {Kind: "reverb"}} {
		request.Place = most
		if _, err := rig.Add(background, request); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := rig.Save(background, &proto.SaveRequest{Place: 1, Name: "One"}); err != nil {
		b.Fatal(err)
	}
	for name, before := range map[string]func(){
		"ready": func() { rig.ahead[1], _ = rig.prepare(rig.presets[1], bearable) },
		"known": func() { clear(rig.ahead) },
		"new":   func() { clear(rig.ahead); rig.shelf.files = nil },
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				before()
				b.StartTimer()
				if err := rig.load(1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
