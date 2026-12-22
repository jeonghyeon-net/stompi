package rig

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// biggest is the largest file a block may play.
const biggest = 64 << 20

// web takes no more at a time than the rig has read, so that gently can slow it.
var web = http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{
	ForceAttemptHTTP2: true, IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 10 * time.Second,
	HTTP2: &http.HTTP2Config{MaxReceiveBufferPerConnection: 64 << 10, MaxReceiveBufferPerStream: 64 << 10},
}}

// gently reads slower the fuller the pedal is, as the sound needs the memory
// too: 330 KB a second at most when it is full.
type gently struct {
	io.Reader
	rig *Rig
}

func (g gently) Read(p []byte) (int, error) {
	n, err := g.Reader.Read(p)
	time.Sleep(time.Duration(float32(3*n)*g.rig.state.Get().Full) * time.Microsecond)
	return n, err
}

// Fetch takes a file from the internet, once a block can play it. The sound
// plays on, and so may the app do other things meanwhile.
func (r *Rig) Fetch(ctx context.Context, q *proto.FetchRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	name, err := r.path(q.File)
	r.mu.Unlock()
	if err != nil {
		return service.Answer(err)
	}
	get, err := http.NewRequestWithContext(ctx, http.MethodGet, q.Url, nil)
	if err != nil {
		return service.Answer(err)
	}
	get.Header.Set("Authorization", "Bearer "+q.Token)
	answer, err := web.Do(get)
	if err != nil {
		return service.Answer(err)
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return service.Answer(errors.New(answer.Status))
	}
	var data []byte
	err = r.write(name+unfinished, gently{answer.Body, r})
	if err == nil {
		data, err = read(r.card, name+unfinished)
	}
	if err == nil {
		err = playable(q.File, data)
	}
	if err != nil {
		_ = r.card.Remove(name + unfinished) // there may be none
		return service.Answer(err)
	}
	if err := r.remember(name, q.File.Source); err != nil {
		return service.Answer(err)
	}
	err = r.shelf.put(name, data, func() error { return r.card.Rename(name+unfinished, name) })
	if err != nil {
		return service.Answer(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replace(q.File, &proto.File{Folder: q.File.Folder, Name: q.File.Name, Size: uint32(len(data)), Source: q.File.Source})
	return service.Answer(nil)
}

// unfinished ends the name of a file that is still being written.
const unfinished = ".part"

// write puts a file on the card as it comes.
func (r *Rig) write(name string, from io.Reader) error {
	if err := r.card.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	file, err := r.card.Create(name)
	if err != nil {
		return err
	}
	size, err := io.Copy(file, io.LimitReader(from, biggest+1))
	if size > biggest {
		err = errors.New("the file is too big")
	}
	return errors.Join(err, file.Close())
}

// playable reports what keeps a block from playing a file.
func playable(f *proto.File, data []byte) error {
	for _, k := range effect.Kinds() {
		if k.Files != f.Folder {
			continue
		}
		if l, ok := k.New().(effect.Loader); ok {
			return l.Load(f.Name, data)
		}
	}
	return nil
}

// remember notes where a file came from.
func (r *Rig) remember(name string, s *proto.Source) error {
	if s == nil {
		return r.db.Delete("source/" + name)
	}
	b, err := protobuf.Marshal(s)
	if err != nil {
		return err
	}
	return r.db.Put("source/"+name, b)
}

func (r *Rig) source(name string) *proto.Source {
	b, err := r.db.Get("source/" + name)
	s := &proto.Source{}
	if err != nil || protobuf.Unmarshal(b, s) != nil {
		return nil
	}
	return s
}

// RenameFile renames a file in every place that plays it. The new file is
// written first, so that a power cut leaves both rather than none.
func (r *Rig) RenameFile(_ context.Context, q *proto.RenameFileRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.rename(q.File, q.Name))
}

func (r *Rig) rename(f *proto.File, to string) error {
	from, err := r.path(f)
	if err != nil {
		return err
	}
	name, err := r.path(&proto.File{Folder: f.Folder, Name: to})
	if err != nil {
		return err
	}
	if r.file(f.Folder, to) != nil {
		return errors.New("a file has that name already")
	}
	old := r.file(f.Folder, f.Name)
	if old == nil {
		return errors.New("no such file")
	}
	data, err := r.shelf.read(from)
	if err != nil {
		return err
	}
	if err := r.write(name, bytes.NewReader(data)); err != nil {
		return err
	}
	if err := r.remember(name, old.Source); err != nil {
		return err
	}
	change := func(chain []*proto.Block) (changed bool) {
		for _, b := range chain {
			if k := effect.Find(b.Kind); k != nil && k.Files == f.Folder && b.File == f.Name {
				b.File, changed = to, true
			}
		}
		return changed
	}
	changed := map[int]*proto.Preset{}
	for place, p := range r.presets {
		if p = protobuf.CloneOf(p); p != nil && change(p.Chain) {
			changed[place] = p
		}
	}
	if err := r.put(changed); err != nil {
		return err
	}
	r.state.Change(func(n *proto.RigState) { change(n.Chain) })
	if err := r.shelf.put(from, nil, func() error { return r.card.Remove(from) }); err != nil {
		return err
	}
	if err := r.remember(from, nil); err != nil {
		return err
	}
	r.replace(f, &proto.File{Folder: f.Folder, Name: to, Size: old.Size, Source: old.Source})
	return nil
}

func (r *Rig) DeleteFile(_ context.Context, q *proto.File) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, err := r.path(q)
	if err == nil {
		err = r.shelf.put(name, nil, func() error { return r.card.Remove(name) })
	}
	if err == nil {
		err = r.remember(name, nil)
	}
	if err != nil {
		return service.Answer(err)
	}
	r.replace(q, nil)
	return service.Answer(nil)
}

// path checks that a file is in a folder of a kind's files, by a plain name.
func (r *Rig) path(f *proto.File) (string, error) {
	if r.card == nil || f == nil || !slices.Contains(folders(), f.Folder) ||
		f.Name == "" || strings.ContainsAny(f.Name, `/\:`) || strings.HasPrefix(f.Name, ".") {
		return "", errors.New("not a file for a block")
	}
	return path.Join(f.Folder, f.Name), nil
}

// folders are those of the kinds that play files.
func folders() (all []string) {
	for _, k := range effect.Kinds() {
		if k.Files != "" && !slices.Contains(all, k.Files) {
			all = append(all, k.Files)
		}
	}
	return all
}

// file finds a file on the card, where names ignore case.
func (r *Rig) file(folder, name string) *proto.File {
	for _, f := range r.files {
		if f.Folder == folder && strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return nil
}

// replace lists a file, or none, in the place of another.
func (r *Rig) replace(old, file *proto.File) {
	listed := r.file(old.Folder, old.Name)
	files := slices.DeleteFunc(slices.Clone(r.files), func(f *proto.File) bool { return f == listed })
	if file != nil {
		files = append(files, file)
	}
	r.files = slices.SortedFunc(slices.Values(files), func(a, b *proto.File) int {
		return cmp.Or(cmp.Compare(a.Folder, b.Folder), cmp.Compare(a.Name, b.Name))
	})
	maps.DeleteFunc(r.ahead, func(_ int, next *prepared) bool {
		return slices.ContainsFunc(next.blocks, func(b *proto.Block) bool {
			k := effect.Find(b.Kind)
			return k != nil && k.Files == old.Folder && strings.EqualFold(b.File, old.Name)
		})
	})
	r.publish()
}

func (r *Rig) readFiles() {
	for _, folder := range folders() {
		entries, _ := r.card.ReadDir(folder) // none yet
		for _, e := range entries {
			name := path.Join(folder, e.Name())
			if strings.HasSuffix(name, unfinished) { // the power failed
				_ = r.card.Remove(name)
				continue
			}
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			f := &proto.File{Folder: folder, Name: e.Name(), Source: r.source(name)}
			if info, err := e.Info(); err == nil {
				f.Size = uint32(info.Size())
			}
			r.files = append(r.files, f)
		}
	}
}

// publish tells the app the presets and the files, with the presets that play
// each. What was prepared may be out of date then.
func (r *Rig) publish() {
	names, gear, users := make([]string, places), make([]*proto.Gear, places), map[string][]uint32{}
	for place, p := range r.presets {
		names[place], gear[place] = p.GetName(), &proto.Gear{}
		for _, b := range p.GetChain() {
			gear[place].Kinds = append(gear[place].Kinds, b.Kind)
			if k := effect.Find(b.Kind); k != nil && k.Files != "" && b.File != "" {
				name := path.Join(k.Files, b.File)
				if !slices.Contains(users[name], uint32(place)) {
					users[name] = append(users[name], uint32(place))
				}
			}
		}
	}
	files := make([]*proto.File, len(r.files))
	for i, f := range r.files {
		files[i] = &proto.File{Folder: f.Folder, Name: f.Name, Size: f.Size, Source: f.Source, Presets: users[path.Join(f.Folder, f.Name)]}
	}
	r.library.Change(func(n *proto.Library) { n.Presets, n.Gear, n.Files = names, gear, files })
	r.lookAheadSoon()
}
