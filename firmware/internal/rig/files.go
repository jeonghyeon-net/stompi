package rig

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math/rand/v2"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/clock"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// biggest is the largest file a block may play.
const biggest = 64 << 20

// web takes no more at a time than the rig has read, so that gently can slow it.
var web = http.Client{Transport: &http.Transport{
	ForceAttemptHTTP2: true, IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 10 * time.Second,
	HTTP2: &http.HTTP2Config{MaxReceiveBufferPerConnection: 64 << 10, MaxReceiveBufferPerStream: 64 << 10},
}}

// standstill is how long a download may stand still. A slow one may take its time.
var standstill = 30 * time.Second

// gently reads slower the fuller the pedal is, as the sound needs the memory
// too: 330 KB a second at most when it is full.
type gently struct {
	io.Reader
	rig   *Rig
	still *time.Timer
}

func (g gently) Read(data []byte) (int, error) {
	n, err := g.Reader.Read(data)
	g.still.Reset(standstill)
	if err != nil && err != io.EOF {
		log.Print("rig: ", err)
		err = errors.New("the internet broke off in the middle: try again")
	}
	time.Sleep(time.Duration(float32(3*n)*g.rig.state.Get().Full) * time.Microsecond)
	return n, err
}

// Fetch takes a file from the internet, once a block can play it. The sound
// plays on, and so may the app do other things meanwhile.
func (r *Rig) Fetch(caller context.Context, request *proto.FetchRequest) (*emptypb.Empty, error) {
	if err := clock.Wait(caller, request.Time); err != nil {
		return service.Answer(err)
	}
	r.filing.RLock()
	defer r.filing.RUnlock()
	r.mu.Lock()
	name, err := r.path(request.File)
	r.mu.Unlock()
	if err != nil {
		return service.Answer(err)
	}
	context, end := context.WithCancel(caller)
	defer end()
	still := time.AfterFunc(standstill, end)
	defer still.Stop()
	get, err := http.NewRequestWithContext(context, http.MethodGet, request.Url, nil)
	if err != nil {
		return service.Answer(err)
	}
	get.Header.Set("Authorization", "Bearer "+request.Token)
	answer, err := web.Do(get)
	if err != nil {
		log.Print(err)
		return service.Answer(errors.New("the pedal could not get it from the internet"))
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, refusal(answer)
	}
	var data []byte
	part := fmt.Sprintf("%s.%x%s", name, rand.Uint32(), unfinished) // the same file may come twice at once
	err = r.write(part, gently{answer.Body, r, still})
	if err == nil {
		data, err = read(r.card, part)
	}
	if err == nil {
		err = playable(request.File, data)
	}
	if err != nil {
		_ = r.card.Remove(part) // there may be none
		return service.Answer(err)
	}
	if err := r.remember(name, request.File.Source); err != nil {
		return service.Answer(err)
	}
	err = r.shelf.put(name, data, func() error { return r.card.Rename(part, name) })
	if err != nil {
		return service.Answer(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replace(request.File, &proto.File{Folder: request.File.Folder, Name: request.File.Name, Size: uint32(len(data)), Source: request.File.Source})
	return service.Answer(r.reload(request.File))
}

// reload has the blocks on the board play a file as it is on the card now, or pass
// the sound through if it is gone.
func (r *Rig) reload(file *proto.File) error {
	blocks, others := slices.Clone(r.state.Get().Chain), &effect.Chain{}
	for i, slot := range r.chain.Slots {
		if !uses(blocks[i], file) {
			others.Slots = append(others.Slots, slot)
		}
	}
	if len(others.Slots) == len(blocks) {
		return nil
	}
	chain, err := r.build(blocks, others, r.fits)
	if err != nil {
		return err
	}
	r.play(chain, true, func(state *proto.RigState) { state.Chain = blocks })
	r.hold()
	return nil
}

// refusal says why a file did not come. The app knows what to do when the token is not
// taken, and when too many requests came from this network: it asks again.
func refusal(answer *http.Response) error {
	text, _ := io.ReadAll(io.LimitReader(answer.Body, 200))
	firewall := answer.Header.Get("X-Vercel-Mitigated") // which forbids more requests for a while
	log.Printf("rig: %s answers %d, firewall %q: %q", answer.Request.URL.Host, answer.StatusCode, firewall, text)
	switch {
	case answer.StatusCode == http.StatusUnauthorized:
		return connect.NewError(connect.CodePermissionDenied, "sign in to TONE3000 again")
	case answer.StatusCode == http.StatusTooManyRequests || firewall != "":
		return connect.NewError(connect.CodeResourceExhausted, "too many requests to TONE3000: try again in a few minutes")
	case answer.StatusCode == http.StatusForbidden && answer.Request.Response == nil: // not where it leads to
		return connect.NewError(connect.CodeFailedPrecondition, "this one is not for the pedal, as its creator may keep it private: choose another one")
	case answer.StatusCode == http.StatusNotFound || answer.StatusCode == http.StatusGone:
		return connect.NewError(connect.CodeFailedPrecondition, "this one is no longer on TONE3000: choose another one")
	}
	return connect.NewError(connect.CodeFailedPrecondition, "TONE3000 does not answer now: try again in a few minutes")
}

// unfinished ends the name of a file that is still being written.
const unfinished = ".part"

// spare is what the card keeps for its folders and for whole clusters.
const spare = 1 << 20

// write puts a file on the card as it comes.
func (r *Rig) write(name string, from io.Reader) error {
	free, _, err := r.card.Space()
	if err != nil {
		return err
	}
	most := min(biggest, free-spare)
	if err := r.card.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	file, err := r.card.Create(name)
	if err != nil {
		return err
	}
	size, err := io.Copy(file, io.LimitReader(from, most+1))
	if size > biggest {
		err = errors.New("the file is too big")
	} else if size > most {
		err = errors.New("the card is full: delete tones that you do not need")
	}
	return errors.Join(err, file.Close())
}

// playable reports what keeps a block from playing a file.
func playable(file *proto.File, data []byte) error {
	for _, kind := range effect.Kinds() {
		if kind.Files != file.Folder {
			continue
		}
		if loader, ok := kind.New().(effect.Loader); ok {
			return loader.Load(file.Name, data)
		}
	}
	return nil
}

// remember notes where a file came from.
func (r *Rig) remember(name string, source *proto.Source) error {
	if source == nil {
		return r.database.Delete("source/" + name)
	}
	data, err := protobuf.Marshal(source)
	if err != nil {
		return err
	}
	return r.database.Put("source/"+name, data)
}

func (r *Rig) source(name string) *proto.Source {
	data, err := r.database.Get("source/" + name)
	source := &proto.Source{}
	if err != nil || protobuf.Unmarshal(data, source) != nil {
		return nil
	}
	return source
}

// RenameFile renames a file in every place that plays it. The new file is
// written first, so that a power cut leaves both rather than none.
func (r *Rig) RenameFile(_ context.Context, request *proto.RenameFileRequest) (*emptypb.Empty, error) {
	r.filing.RLock()
	defer r.filing.RUnlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.rename(request.File, request.Name))
}

func (r *Rig) rename(file *proto.File, to string) error {
	from, err := r.path(file)
	if err != nil {
		return err
	}
	name, err := r.path(&proto.File{Folder: file.Folder, Name: to})
	if err != nil {
		return err
	}
	old := r.file(file.Folder, file.Name)
	if old == nil {
		return errors.New("no such file")
	}
	leave := func() error { return r.card.Remove(from) }
	if there := r.file(file.Folder, to); there == nil {
		data, err := r.shelf.read(from)
		if err != nil {
			return err
		}
		if err := r.write(name, bytes.NewReader(data)); err != nil {
			return err
		}
	} else if there != old || from == name {
		return errors.New("a file has that name already")
	} else { // only capitals change, which are the same name for the card
		leave = func() error { return r.card.Rename(from, name) }
	}
	if err := r.remember(name, old.Source); err != nil {
		return err
	}
	change := func(chain []*proto.Block) (changed bool) {
		for _, block := range chain {
			if kind := effect.Find(block.Kind); kind == nil || kind.Files != file.Folder {
				continue
			}
			for _, name := range []*string{&block.File, &block.Second} {
				if *name == file.Name {
					*name, changed = to, true
				}
			}
		}
		return changed
	}
	changed := map[int]*proto.Preset{}
	for place, preset := range r.presets {
		if preset = protobuf.CloneOf(preset); preset != nil && change(preset.Chain) {
			changed[place] = preset
		}
	}
	if err := r.put(changed); err != nil {
		return err
	}
	change(r.unsaved.state.GetChain())
	r.tell(func(state *proto.RigState) { change(state.Chain) })
	if err := r.shelf.put(from, nil, leave); err != nil {
		return err
	}
	if err := r.remember(from, nil); err != nil {
		return err
	}
	r.replace(file, &proto.File{Folder: file.Folder, Name: to, Size: old.Size, Source: old.Source})
	return nil
}

func (r *Rig) DeleteFile(_ context.Context, file *proto.File) (*emptypb.Empty, error) {
	r.filing.RLock()
	defer r.filing.RUnlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	name, err := r.path(file)
	if err == nil {
		err = r.shelf.put(name, nil, func() error { return r.card.Remove(name) })
	}
	if err == nil {
		err = r.remember(name, nil)
	}
	if err != nil {
		return service.Answer(err)
	}
	r.replace(file, nil)
	return service.Answer(r.reload(file))
}

// path checks that a file is in a folder of a kind's files, by a plain name.
func (r *Rig) path(file *proto.File) (string, error) {
	if r.card == nil || file == nil || !slices.Contains(Folders(), file.Folder) ||
		file.Name == "" || strings.ContainsAny(file.Name, `/\:`) || strings.HasPrefix(file.Name, ".") {
		return "", errors.New("not a file for a block")
	}
	return path.Join(file.Folder, file.Name), nil
}

// Folders are those of the kinds that play files.
func Folders() (all []string) {
	for _, kind := range effect.Kinds() {
		if kind.Files != "" && !slices.Contains(all, kind.Files) {
			all = append(all, kind.Files)
		}
	}
	return all
}

// file finds a file on the card, where names ignore case.
func (r *Rig) file(folder, name string) *proto.File {
	for _, file := range r.files {
		if file.Folder == folder && strings.EqualFold(file.Name, name) {
			return file
		}
	}
	return nil
}

// replace lists a file, or none, in the place of another.
func (r *Rig) replace(old, file *proto.File) {
	listed := r.file(old.Folder, old.Name)
	files := slices.DeleteFunc(slices.Clone(r.files), func(listedFile *proto.File) bool { return listedFile == listed })
	if file != nil {
		files = append(files, file)
	}
	r.files = slices.SortedFunc(slices.Values(files), func(first, second *proto.File) int {
		return cmp.Or(cmp.Compare(first.Folder, second.Folder), cmp.Compare(first.Name, second.Name))
	})
	maps.DeleteFunc(r.ahead, func(_ int, next *prepared) bool {
		return slices.ContainsFunc(next.blocks, func(block *proto.Block) bool { return uses(block, old) })
	})
	r.publish()
}

// uses tells whether a block plays a file, as its first or its second.
func uses(block *proto.Block, file *proto.File) bool {
	kind := effect.Find(block.Kind)
	return kind != nil && kind.Files == file.Folder && (strings.EqualFold(block.File, file.Name) || strings.EqualFold(block.Second, file.Name))
}

func (r *Rig) readFiles() {
	for _, folder := range Folders() {
		entries, _ := r.card.ReadDir(folder) // none yet
		for _, entry := range entries {
			name := path.Join(folder, entry.Name())
			if strings.HasSuffix(name, unfinished) { // the power failed
				_ = r.card.Remove(name)
				continue
			}
			if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			file := &proto.File{Folder: folder, Name: entry.Name(), Source: r.source(name)}
			if information, err := entry.Info(); err == nil {
				file.Size = uint32(information.Size())
			}
			r.files = append(r.files, file)
		}
	}
}

// publish tells the app the presets and the files, with the presets that play
// each. What was prepared may be out of date then.
func (r *Rig) publish() {
	names, gear, users := make([]string, places), make([]*proto.Gear, places), map[string][]uint32{}
	for place, preset := range r.presets {
		names[place], gear[place] = preset.GetName(), &proto.Gear{}
		for _, block := range preset.GetChain() {
			kind := effect.Find(block.Kind)
			look := &proto.Look{Off: !block.On, File: block.File}
			if kind != nil && len(kind.Parameters[0].Choices) > 0 && len(block.Values) > 0 {
				look.Choice = uint32(block.Values[0])
			}
			gear[place].Kinds, gear[place].Looks = append(gear[place].Kinds, block.Kind), append(gear[place].Looks, look)
			for _, file := range []string{block.File, block.Second} {
				if kind == nil || kind.Files == "" || file == "" {
					continue
				}
				if name := path.Join(kind.Files, file); !slices.Contains(users[name], uint32(place)) {
					users[name] = append(users[name], uint32(place))
				}
			}
		}
	}
	files := make([]*proto.File, len(r.files))
	for i, file := range r.files {
		files[i] = &proto.File{Folder: file.Folder, Name: file.Name, Size: file.Size, Source: file.Source, Presets: users[path.Join(file.Folder, file.Name)]}
	}
	free, total, _ := r.card.Space()
	r.library.Change(func(library *proto.Library) {
		library.Presets, library.Gear, library.Files, library.Free, library.Total = names, gear, files, uint64(free), uint64(total)
	})
	r.tell(func(*proto.RigState) {}) // the switches have the names of presets
	r.lookAheadSoon()
}
