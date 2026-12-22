package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jeonghyeon-net/go-raspi5/kv"
)

func TestLater(t *testing.T) {
	var files [2]*os.File
	for i, name := range []string{"one", "two"} {
		file, err := os.Create(filepath.Join(t.TempDir(), name))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		files[i] = file
	}
	database, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	later := Later{Database: database}
	for level := range byte(100) {
		later.Put("level", []byte{level})
	}
	later.Put("preset", []byte{3})
	if before, _ := files[0].Stat(); before.Size() > 100 {
		t.Errorf("wrote %d bytes at once", before.Size())
	}
	later.Write()
	level, _ := database.Get("level")
	preset, _ := database.Get("preset")
	if string(level) != "\x63" || string(preset) != "\x03" {
		t.Errorf("level %v, preset %v", level, preset)
	}
	if after, _ := files[0].Stat(); after.Size() > 100 {
		t.Errorf("%d bytes for two values", after.Size())
	}
}
