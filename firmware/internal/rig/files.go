package rig

import (
	"context"
	"errors"
	"io"
	"io/fs"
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

var web = http.Client{Timeout: 5 * time.Minute}

// Fetch takes a file from the internet. The sound plays on, and so may the
// app do other things meanwhile.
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
	data, err := io.ReadAll(io.LimitReader(answer.Body, biggest+1))
	if err == nil && len(data) > biggest {
		err = errors.New("the file is too big")
	}
	if err != nil {
		return service.Answer(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.keep(q.File, name, data))
}

// keep writes a file, once a block can play it, with where it came from.
func (r *Rig) keep(f *proto.File, name string, data []byte) error {
	for _, k := range effect.Kinds() {
		if l, ok := k.New().(effect.Loader); ok && k.Files == f.Folder {
			if err := l.Load(f.Name, data); err != nil {
				return err
			}
			break
		}
	}
	if err := r.card.MkdirAll(f.Folder, 0o755); err != nil {
		return err
	}
	if err := r.card.WriteFile(name, data, 0o644); err != nil {
		return err
	}
	if err := r.remember(name, f.Source); err != nil {
		return err
	}
	return r.list()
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
	if _, err := fs.Stat(r.card, name); err == nil {
		return errors.New("a file has that name already")
	}
	data, err := fs.ReadFile(r.card, from)
	if err != nil {
		return err
	}
	if err := r.card.WriteFile(name, data, 0o644); err != nil {
		return err
	}
	if err := r.remember(name, r.source(from)); err != nil {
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
	presets, err := r.presets()
	if err != nil {
		return err
	}
	for place, p := range presets {
		if p == nil || !change(p.Chain) {
			continue
		}
		if err := r.put(place, p); err != nil {
			return err
		}
	}
	r.state.Change(func(n *proto.RigState) { change(n.Chain) })
	if err := r.card.Remove(from); err != nil {
		return err
	}
	if err := r.remember(from, nil); err != nil {
		return err
	}
	return r.list()
}

func (r *Rig) DeleteFile(_ context.Context, q *proto.File) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, err := r.path(q)
	if err == nil {
		err = r.card.Remove(name)
	}
	if err == nil {
		err = r.remember(name, nil)
	}
	if err != nil {
		return service.Answer(err)
	}
	return service.Answer(r.list())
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

// list reads the presets and the files into the library.
func (r *Rig) list() error {
	presets, err := r.presets()
	if err != nil {
		return err
	}
	names, gear, users := make([]string, places), make([]*proto.Gear, places), map[string][]uint32{}
	for place, p := range presets {
		gear[place] = &proto.Gear{}
		if p == nil {
			continue
		}
		names[place] = p.Name
		for _, b := range p.Chain {
			gear[place].Kinds = append(gear[place].Kinds, b.Kind)
			if k := effect.Find(b.Kind); k != nil && k.Files != "" && b.File != "" {
				name := path.Join(k.Files, b.File)
				if !slices.Contains(users[name], uint32(place)) {
					users[name] = append(users[name], uint32(place))
				}
			}
		}
	}
	var files []*proto.File
	for _, folder := range folders() {
		entries, _ := r.card.ReadDir(folder) // none yet
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			name := path.Join(folder, e.Name())
			f := &proto.File{Folder: folder, Name: e.Name(), Source: r.source(name), Presets: users[name]}
			if info, err := e.Info(); err == nil {
				f.Size = uint32(info.Size())
			}
			files = append(files, f)
		}
	}
	r.library.Change(func(n *proto.Library) { n.Presets, n.Gear, n.Files = names, gear, files })
	return nil
}
