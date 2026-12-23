package storage

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"path"
	"testing"

	"github.com/jeonghyeon-net/go-raspi5/disk"
)

const page = 4096

// card is an SD card that keeps only the pages which were written.
type card struct {
	size  int64
	pages map[int64][]byte
	power int // bytes that it still writes, or negative for no limit
}

func (c *card) Size() int64 { return c.size }

func (c *card) ReadAt(data []byte, offset int64) (read int, err error) {
	if left := c.size - offset; int64(len(data)) > left {
		data, err = data[:max(left, 0)], io.EOF
	}
	for read < len(data) {
		at := offset + int64(read)
		part := data[read:min(len(data), read+page-int(at%page))]
		clear(part)
		if data := c.pages[at/page]; data != nil {
			copy(part, data[at%page:])
		}
		read += len(part)
	}
	return read, err
}

func (c *card) WriteAt(data []byte, offset int64) (written int, err error) {
	if c.power >= 0 {
		if len(data) > c.power {
			data, err = data[:c.power/512*512], errors.New("no power")
		}
		c.power -= min(len(data), c.power)
		if err != nil {
			c.power = 0
		}
	}
	for written < len(data) {
		at := offset + int64(written)
		kept := make([]byte, page) // the old one may belong to a copy of the card
		copy(kept, c.pages[at/page])
		written += copy(kept[at%page:], data[written:])
		c.pages[at/page] = kept
	}
	return written, err
}

func (c *card) copy(power int) *card { return &card{c.size, maps.Clone(c.pages), power} }

// fresh is a card as the image is written to it, in use for a while.
func fresh(t *testing.T, size int64, files map[string][]byte) *card {
	t.Helper()
	card := &card{size, map[int64][]byte{}, -1}
	table := make([]byte, 512)
	copy(table[446:], "\x00\xfe\xff\xff\x0c\xfe\xff\xff\x00\x08\x00\x00\x00\xf8\x01\x00\x00")
	copy(table[510:], "\x55\xaa")
	_, err := card.WriteAt(table, 0)
	partitions, listed := disk.Partitions(card)
	if err := errors.Join(err, listed); err != nil || len(partitions) != 1 {
		t.Fatal(partitions, err)
	}
	if err := disk.Format(partitions[0], "STOMPI"); err != nil {
		t.Fatal(err)
	}
	boot, err := disk.Open(card)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		err = errors.Join(err, boot.MkdirAll(path.Dir(name), 0), boot.WriteFile(name, data, 0))
	}
	if err != nil {
		t.Fatal(err)
	}
	return card
}

func tones() map[string][]byte {
	files := map[string][]byte{"kernel": bytes.Repeat([]byte("boots"), 1<<18)}
	for i, name := range []string{"models/one.nam", "models/two.nam", "impulses/three.wav"} {
		files[name] = bytes.Repeat([]byte{byte(i), 1, 2, 3, 4, 5, 6}, 100_000)
	}
	return files
}

// start does what the pedal does, and checks that its files are there first.
func start(t *testing.T, card *card, files map[string][]byte) (*Storage, error) {
	t.Helper()
	storage, err := Open(card, []string{"models", "impulses", "none"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, storage, storage.Files(), files)
	err = storage.Grow()
	if err == nil {
		used := storage.tones == nil
		err = storage.Move(func(moved Files) {
			used = moved.FS == storage.tones
			check(t, storage, moved, files)
		})
		if err == nil && !used {
			t.Error("the pedal goes on with the files that were removed")
		}
	}
	return storage, err
}

func check(t *testing.T, storage *Storage, used Files, files map[string][]byte) {
	t.Helper()
	for name, want := range files {
		from := used.FS
		if name == "kernel" {
			from = storage.Boot
		}
		if got, err := fs.ReadFile(from, name); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s has %d bytes, %v", name, len(got), err)
		}
	}
}

func TestSizes(t *testing.T) {
	for _, size := range []int64{64 << 20, 128 << 20, 319 << 20, 320 << 20, 8e9, 512e9, 1e12} {
		card, files := fresh(t, size, tones()), tones()
		storage, err := start(t, card, files)
		if err != nil {
			t.Fatal(size, err)
		}
		_, total, err := storage.Files().Space()
		if grows := size >= 320<<20; (storage.tones != nil) != grows || err != nil || grows && total < (size-64<<20)*93/100 {
			t.Errorf("a card of %d bytes has %d for files, %v", size, total, err)
		}
		if entries, _ := storage.Boot.ReadDir("models"); storage.tones != nil && len(entries) > 0 {
			t.Errorf("%v is still on the first partition", entries)
		}
	}
}

// TestPowerCut cuts the power anywhere, a few times in a row.
func TestPowerCut(t *testing.T) {
	files := tones()
	before := fresh(t, 1e9, files)
	card := before.copy(1 << 30)
	if _, err := start(t, card, files); err != nil {
		t.Fatal(err)
	}
	written := 1<<30 - card.power
	cuts := 0
	for range 300 {
		card = before.copy(0)
		for {
			card.power = rand.IntN(written)
			if _, err := start(t, card, files); err == nil {
				break
			}
			cuts++
		}
		storage, err := start(t, card.copy(-1), files)
		if left, _ := storage.Boot.ReadDir("models"); err != nil || storage.tones == nil || len(left) > 0 {
			t.Fatalf("in the end %v is left, %v", left, err)
		}
	}
	t.Logf("%d power cuts in %d bytes", cuts, written)
}

func TestLeavesOthersAlone(t *testing.T) {
	for name, entry := range map[string]string{
		"linux":  "\x00\x00\x00\x00\x83\x00\x00\x00\x00\x00\x10\x00\x00\x00\x10\x00",
		"broken": "\x00\x00\x00\x00\x0c\x00\x00\x00\x00\x00\x10\x00\x00\x00\x10\x00",
	} {
		card, files := fresh(t, 2e9, tones()), tones()
		if _, err := card.WriteAt([]byte(entry), 446+16); err != nil {
			t.Fatal(err)
		}
		before := card.copy(0)
		if storage, err := start(t, card, files); err != nil || storage.Files().FS != storage.Boot {
			t.Errorf("%s: %v", name, err)
		}
		if !maps.EqualFunc(card.pages, before.pages, bytes.Equal) {
			t.Errorf("%s: the card changed", name)
		}
	}
}

func TestRoomForUpdates(t *testing.T) {
	card := fresh(t, 64<<20, nil)
	storage, err := Open(card, nil)
	if err != nil {
		t.Fatal(err)
	}
	free, _, _ := storage.Files().Space()
	if all, _, _ := storage.Boot.Space(); all-free != reserved {
		t.Errorf("tones may take %d of %d bytes", free, all)
	}
	if err := storage.Boot.WriteFile("kernel", make([]byte, 50<<20), 0); err != nil {
		t.Fatal(err)
	}
	if free, _, _ := storage.Files().Space(); free != 0 {
		t.Errorf("tones may take %d bytes of a full card", free)
	}
}
