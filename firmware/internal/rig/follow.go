package rig

import (
	"context"
	"path"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Follow sends the chain in full once, and then the blocks that changed.
func (r *Rig) Follow(context context.Context, _ *emptypb.Empty, stream proto.RigFollowServerStream) error {
	before := &proto.RigState{}
	return r.state.Watch(context, func(now *proto.RigState) error {
		message := &proto.RigState{Preset: now.Preset, Changed: now.Changed, Tempo: now.Tempo, Catalog: now.Catalog,
			Full: now.Full, Late: now.Late, Looper: now.Looper}
		for _, block := range now.Chain {
			if i := find(before.Chain, block.Id); i >= 0 && protobuf.Equal(before.Chain[i], block) {
				block = &proto.Block{Id: block.Id}
			}
			message.Chain = append(message.Chain, block)
		}
		if !protobuf.Equal(before.Stage, now.Stage) {
			message.Stage = now.Stage
		}
		if !protobuf.Equal(before.Bindings, now.Bindings) {
			message.Bindings = now.Bindings
		}
		if !protobuf.Equal(before.Controls, now.Controls) {
			message.Controls = now.Controls
		}
		before = now
		return stream.Send(message)
	})
}

// FollowLibrary sends the library in full, or only its version if the app has it
// already, and then what changes.
func (r *Rig) FollowLibrary(context context.Context, request *proto.FollowLibraryRequest, stream proto.RigFollowLibraryServerStream) error {
	before, first := &proto.Library{}, true
	return r.library.Watch(context, func(now *proto.Library) error {
		change := &proto.LibraryChange{}
		current := version(now)
		if !first || current != request.Version {
			change = difference(before, now)
			change.Whole = first
		}
		change.Version = current
		before, first = now, false
		return stream.Send(change)
	})
}

func difference(before, now *proto.Library) *proto.LibraryChange {
	change := &proto.LibraryChange{Presets: map[uint32]*proto.PresetSummary{}, Free: now.Free, Total: now.Total}
	summary := func(library *proto.Library, place int) *proto.PresetSummary {
		if place >= len(library.Presets) || library.Presets[place] == "" {
			return &proto.PresetSummary{}
		}
		return &proto.PresetSummary{Name: library.Presets[place], Gear: library.Gear[place]}
	}
	for place := range now.Presets {
		if preset := summary(now, place); !protobuf.Equal(preset, summary(before, place)) {
			change.Presets[uint32(place)] = preset
		}
	}
	gone := map[string]*proto.File{}
	for _, file := range before.Files {
		gone[path.Join(file.Folder, file.Name)] = file
	}
	for _, file := range now.Files {
		name := path.Join(file.Folder, file.Name)
		if !protobuf.Equal(gone[name], file) {
			change.Files = append(change.Files, file)
		}
		delete(gone, name)
	}
	for _, file := range gone {
		change.Gone = append(change.Gone, &proto.File{Folder: file.Folder, Name: file.Name})
	}
	return change
}
