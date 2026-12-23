package rig

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// The second file of a block is kept, renamed and told of like the first.
func TestPair(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "impulses"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"first.wav", "second.wav"} {
		if err := os.WriteFile(filepath.Join(folder, "impulses", name), waves(48000, 1+i, 4800, uint32(i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rig, _, _ := open(t, folder)
	background, must := context.Background(), check(t)
	must(rig.Add(background, &proto.AddRequest{Kind: "impulse-response", File: "first.wav"}))
	now := func() *proto.Block { return rig.state.Get().Chain[0] }
	if len(now().Idle) != 3 {
		t.Errorf("without a second file %v are idle", now().Idle)
	}
	must(rig.Choose(background, &proto.ChooseRequest{Id: now().Id, File: "second.wav", Second: true}))
	if now().File != "first.wav" || now().Second != "second.wav" || len(now().Idle) > 0 {
		t.Errorf("chosen: %v", now())
	}
	must(rig.Save(background, &proto.SaveRequest{Place: 2, Name: "Pair"}))
	must(rig.RenameFile(background, &proto.RenameFileRequest{File: &proto.File{Folder: "impulses", Name: "second.wav"}, Name: "other.wav"}))
	if now().Second != "other.wav" || rig.presets[2].Chain[0].Second != "other.wav" {
		t.Errorf("renamed: %v and %v", now(), rig.presets[2].Chain[0])
	}
	if file := rig.file("impulses", "other.wav"); file == nil {
		t.Error("it is not listed")
	}
	for _, file := range rig.library.Get().Files {
		if len(file.Presets) != 1 {
			t.Errorf("%s is in the presets %v", file.Name, file.Presets)
		}
	}
	must(rig.Choose(background, &proto.ChooseRequest{Id: now().Id, Second: true}))
	if now().Second != "" || len(now().Idle) != 3 {
		t.Errorf("taken away: %v", now())
	}
	must(rig.Load(background, &proto.PresetRequest{Place: 2}))
	if now().Second != "other.wav" {
		t.Errorf("loaded: %v", now())
	}
	must(rig.Add(background, &proto.AddRequest{Kind: "impulse-response", File: "first.wav", Second: "other.wav"}))
	if now().Second != "other.wav" {
		t.Errorf("added: %v", now())
	}
	must(rig.DeleteFile(background, &proto.File{Folder: "impulses", Name: "other.wav"}))
	if len(now().Idle) != 3 || now().File != "first.wav" {
		t.Errorf("deleted: %v", now())
	}
}
