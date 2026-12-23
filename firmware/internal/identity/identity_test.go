package identity

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// card is a folder with the files of a database.
type card string

func (c card) open(t *testing.T) *kv.DB {
	t.Helper()
	var files [2]*os.File
	for i, name := range []string{"one", "two"} {
		file, err := os.OpenFile(filepath.Join(string(c), name), os.O_RDWR|os.O_CREATE, 0o600)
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
	return database
}

func (c card) copy(t *testing.T) card {
	t.Helper()
	other := t.TempDir()
	if err := os.CopyFS(other, os.DirFS(string(c))); err != nil {
		t.Fatal(err)
	}
	return card(other)
}

func put(t *testing.T, database *kv.DB, key string, value []byte) {
	t.Helper()
	if err := database.Put(key, value); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, database *kv.DB, serial uint64) *proto.IdentityState {
	t.Helper()
	identity, err := New(database, serial)
	if err != nil {
		t.Fatal(err)
	}
	return identity.Get()
}

func content(t *testing.T, database *kv.DB) map[string]string {
	t.Helper()
	all := map[string]string{}
	for key := range database.Keys("") {
		value, err := database.Get(key)
		if err != nil {
			t.Fatal(err)
		}
		all[key] = string(value)
	}
	return all
}

const first, second = 0x1122334455667788, 0x1122334455667789

func TestEveryPedalIsAnother(t *testing.T) {
	one, two := start(t, card(t.TempDir()).open(t), first), start(t, card(t.TempDir()).open(t), second)
	if one.Id == two.Id || one.Name == two.Name || len(one.Id) != 8 {
		t.Errorf("%v and %v", one, two)
	}
	if one.Name != "StomPi "+strings.ToUpper(one.Id[:4]) {
		t.Errorf("name %q of %s", one.Name, one.Id)
	}
	if strings.Contains("1122334455667788", one.Id) {
		t.Error("the serial number shows")
	}
}

// A pedal from before goes on with what it has: the phones it knows stay.
func TestPedalFromBefore(t *testing.T) {
	database := card(t.TempDir()).open(t)
	put(t, database, "key", []byte("secret"))
	put(t, database, "phone/anna", nil)
	start(t, database, first)
	if now := content(t, database); now["key"] != "secret" || len(now) != 3 {
		t.Errorf("%v", now)
	}
}

// A board that does not tell its number is still another pedal than the next one.
func TestBoardWithoutNumber(t *testing.T) {
	folder := card(t.TempDir())
	one, two := start(t, folder.open(t), 0), start(t, card(t.TempDir()).open(t), 0)
	if one.Id == two.Id || len(one.Id) != 8 {
		t.Errorf("%v and %v", one, two)
	}
	if again := start(t, folder.open(t), 0); again.Id != one.Id {
		t.Errorf("%s is %s after a restart", one.Id, again.Id)
	}
	// one that only once does not tell stays who it is
	database := card(t.TempDir()).open(t)
	before := start(t, database, first)
	put(t, database, "name", []byte("Stage"))
	if now := start(t, database, 0); now.Id != before.Id || now.Name != "Stage" {
		t.Errorf("%v became %v", before, now)
	}
}

func TestCopiedCard(t *testing.T) {
	original := card(t.TempDir())
	database := original.open(t)
	before := start(t, database, first)
	for key, value := range map[string]string{"key": "secret", "name": "Stage", "phone/anna": "", "controller": "feet", "controllers": "more feet",
		"downloaded": "v1", "preset/1": "Crunch", "sound": "loud", "wifi": "home"} {
		put(t, database, key, []byte(value))
	}
	was := content(t, database)

	database = original.copy(t).open(t)
	copied := start(t, database, second)
	if copied.Id == before.Id || copied.Name == "Stage" {
		t.Errorf("the copy is still %v", copied)
	}
	now := content(t, database)
	for _, key := range []string{"key", "name", "phone/anna", "controller", "controllers", "downloaded"} {
		if _, there := now[key]; there {
			t.Errorf("the copy has the other pedal's %s", key)
		}
	}
	if now["preset/1"] != "Crunch" || now["sound"] != "loud" || now["wifi"] != "home" {
		t.Errorf("the copy lost %v", now)
	}

	// both boards keep their own identity on the card, however often it moves
	put(t, database, "key", []byte("another"))
	put(t, database, "name", []byte("Studio"))
	copy := content(t, database)
	for range 3 {
		if back := start(t, database, first); back.Id != before.Id || back.Name != "Stage" {
			t.Errorf("back in the first pedal it is %v", back)
		}
		now := content(t, database)
		for key, value := range was {
			if now[key] != value {
				t.Errorf("%s was %q, and is %q", key, value, now[key])
			}
		}
		if again := start(t, database, second); again.Id != copied.Id || again.Name != "Studio" {
			t.Errorf("again in the second pedal it is %v", again)
		}
		if now := content(t, database); now["key"] != "another" || len(now) != len(copy) {
			t.Errorf("%v\nwas %v", now, copy)
		}
	}
}

func TestRename(t *testing.T) {
	folder := card(t.TempDir())
	database := folder.open(t)
	identity, err := New(database, first)
	if err != nil {
		t.Fatal(err)
	}
	original := identity.Get().Name
	rename := func(name string) error {
		_, err := identity.Rename(context.Background(), &proto.RenameRequest{Name: name})
		return err
	}
	if err := rename("  거실 페달 "); err != nil || identity.Get().Name != "거실 페달" {
		t.Errorf("%q, %v", identity.Get().Name, err)
	}
	for _, wrong := range []string{strings.Repeat("가", 10), "two\nlines"} {
		if rename(wrong) == nil {
			t.Errorf("%q is a name", wrong)
		}
	}
	if now := start(t, folder.open(t), first); now.Name != "거실 페달" {
		t.Errorf("%q after a restart", now.Name)
	}
	if err := rename(""); err != nil || identity.Get().Name != original {
		t.Errorf("%q, %v", identity.Get().Name, err)
	}
}
