package rig

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

// biggest is the largest file a block may play.
const biggest = 16 << 20

// Upload takes a file in pieces, in order, and keeps it once it is whole.
func (r *Rig) Upload(_ context.Context, q *proto.FileUpload) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, err := r.path(q.File)
	if err != nil {
		return service.Answer(err)
	}
	if q.Offset == 0 {
		r.upload = r.upload[:0]
	}
	if int(q.Offset) != len(r.upload) || len(r.upload)+len(q.Data) > biggest {
		return service.Answer(fmt.Errorf("expected byte %d", len(r.upload)))
	}
	r.upload = append(r.upload, q.Data...)
	if !q.Last {
		return service.Answer(nil)
	}
	if err := r.card.MkdirAll(q.File.Folder, 0o755); err != nil {
		return service.Answer(err)
	}
	if err := r.card.WriteFile(name, r.upload, 0o644); err != nil {
		return service.Answer(err)
	}
	r.upload = nil
	return service.Answer(r.list())
}

func (r *Rig) DeleteFile(_ context.Context, q *proto.File) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, err := r.path(q)
	if err == nil {
		err = r.card.Remove(name)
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
	names, err := r.names()
	if err != nil {
		return err
	}
	var files []*proto.File
	for _, folder := range folders() {
		entries, _ := r.card.ReadDir(folder) // none yet
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				files = append(files, &proto.File{Folder: folder, Name: e.Name()})
			}
		}
	}
	r.library.Change(func(n *proto.Library) { n.Presets, n.Files = names, files })
	return nil
}
