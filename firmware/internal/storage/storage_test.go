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

func (c *card) ReadAt(b []byte, off int64) (n int, err error) {
	if left := c.size - off; int64(len(b)) > left {
		b, err = b[:max(left, 0)], io.EOF
	}
	for n < len(b) {
		at := off + int64(n)
		part := b[n:min(len(b), n+page-int(at%page))]
		clear(part)
		if data := c.pages[at/page]; data != nil {
			copy(part, data[at%page:])
		}
		n += len(part)
	}
	return n, err
}

func (c *card) WriteAt(b []byte, off int64) (n int, err error) {
	if c.power >= 0 {
		if len(b) > c.power {
			b, err = b[:c.power/512*512], errors.New("no power")
		}
		c.power -= min(len(b), c.power)
		if err != nil {
			c.power = 0
		}
	}
	for n < len(b) {
		at := off + int64(n)
		data := make([]byte, page) // the old one may belong to a copy of the card
		copy(data, c.pages[at/page])
		n += copy(data[at%page:], b[n:])
		c.pages[at/page] = data
	}
	return n, err
}

func (c *card) copy(power int) *card { return &card{c.size, maps.Clone(c.pages), power} }

// fresh is a card as the image is written to it, in use for a while.
func fresh(t *testing.T, size int64, files map[string][]byte) *card {
	t.Helper()
	c := &card{size, map[int64][]byte{}, -1}
	table := make([]byte, 512)
	copy(table[446:], "\x00\xfe\xff\xff\x0c\xfe\xff\xff\x00\x08\x00\x00\x00\xf8\x01\x00\x00")
	copy(table[510:], "\x55\xaa")
	_, err := c.WriteAt(table, 0)
	partitions, listed := disk.Partitions(c)
	if err := errors.Join(err, listed); err != nil || len(partitions) != 1 {
		t.Fatal(partitions, err)
	}
	if err := disk.Format(partitions[0], "STOMPI"); err != nil {
		t.Fatal(err)
	}
	boot, err := disk.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		err = errors.Join(err, boot.MkdirAll(path.Dir(name), 0), boot.WriteFile(name, data, 0))
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func tones() map[string][]byte {
	files := map[string][]byte{"kernel": bytes.Repeat([]byte("boots"), 1<<18)}
	for i, name := range []string{"models/one.nam", "models/two.nam", "impulses/three.wav"} {
		files[name] = bytes.Repeat([]byte{byte(i), 1, 2, 3, 4, 5, 6}, 100_000)
	}
	return files
}

// start does what the pedal does, and checks that its files are there first.
func start(t *testing.T, c *card, files map[string][]byte) (*Storage, error) {
	t.Helper()
	s, err := Open(c, []string{"models", "impulses", "none"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, s, s.Files(), files)
	err = s.Grow()
	if err == nil {
		err = s.Move(func(moved Files) { check(t, s, moved, files) })
	}
	return s, err
}

func check(t *testing.T, s *Storage, used Files, files map[string][]byte) {
	t.Helper()
	for name, want := range files {
		from := used.FS
		if name == "kernel" {
			from = s.Boot
		}
		if got, err := fs.ReadFile(from, name); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s has %d bytes, %v", name, len(got), err)
		}
	}
}

func TestSizes(t *testing.T) {
	for _, size := range []int64{64 << 20, 128 << 20, 319 << 20, 320 << 20, 8e9, 512e9, 1e12} {
		c, files := fresh(t, size, tones()), tones()
		s, err := start(t, c, files)
		if err != nil {
			t.Fatal(size, err)
		}
		_, total, err := s.Files().Space()
		if grows := size >= 320<<20; (s.tones != nil) != grows || err != nil || grows && total < (size-64<<20)*93/100 {
			t.Errorf("a card of %d bytes has %d for files, %v", size, total, err)
		}
		if entries, _ := s.Boot.ReadDir("models"); s.tones != nil && len(entries) > 0 {
			t.Errorf("%v is still on the first partition", entries)
		}
	}
}

// TestPowerCut cuts the power anywhere, a few times in a row.
func TestPowerCut(t *testing.T) {
	files := tones()
	before := fresh(t, 1e9, files)
	c := before.copy(1 << 30)
	if _, err := start(t, c, files); err != nil {
		t.Fatal(err)
	}
	written := 1<<30 - c.power
	cuts := 0
	for range 300 {
		c = before.copy(0)
		for {
			c.power = rand.IntN(written)
			if _, err := start(t, c, files); err == nil {
				break
			}
			cuts++
		}
		s, err := start(t, c.copy(-1), files)
		if left, _ := s.Boot.ReadDir("models"); err != nil || s.tones == nil || len(left) > 0 {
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
		c, files := fresh(t, 2e9, tones()), tones()
		if _, err := c.WriteAt([]byte(entry), 446+16); err != nil {
			t.Fatal(err)
		}
		before := c.copy(0)
		if s, err := start(t, c, files); err != nil || s.Files().FS != s.Boot {
			t.Errorf("%s: %v", name, err)
		}
		if !maps.EqualFunc(c.pages, before.pages, bytes.Equal) {
			t.Errorf("%s: the card changed", name)
		}
	}
}

func TestRoomForUpdates(t *testing.T) {
	c := fresh(t, 64<<20, nil)
	s, err := Open(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	free, _, _ := s.Files().Space()
	if all, _, _ := s.Boot.Space(); all-free != reserved {
		t.Errorf("tones may take %d of %d bytes", free, all)
	}
	if err := s.Boot.WriteFile("kernel", make([]byte, 50<<20), 0); err != nil {
		t.Fatal(err)
	}
	if free, _, _ := s.Files().Space(); free != 0 {
		t.Errorf("tones may take %d bytes of a full card", free)
	}
}
