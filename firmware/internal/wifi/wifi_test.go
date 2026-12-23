package wifi

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// router has the network Home, and one that hides.
type router struct {
	wifi   *Wifi
	joined []string
	during func()
}

func (r *router) Scan(context.Context) ([]wifi.Network, error) {
	return []wifi.Network{{SSID: "Home"}, {SSID: "\x00\x00"}, {SSID: "Home"}}, nil
}

func (r *router) Join(_ context.Context, name, password string) error {
	r.joined = append(r.joined, name)
	r.wifi.link(false)
	if r.during != nil {
		r.during()
	}
	switch {
	case name != "Home" && name != "Hidden":
		return wifi.ErrNotFound
	case password != "password":
		return wifi.ErrPassphrase
	}
	r.wifi.link(true)
	return nil
}

func (r *router) Leave() error {
	r.wifi.link(false)
	return nil
}

func TestWifi(t *testing.T) {
	background, files := context.Background(), [2]*os.File{}
	for i := range files {
		files[i], _ = os.Create(filepath.Join(t.TempDir(), "database"))
	}
	database, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	start := func() (*Wifi, *router) {
		w := New(database)
		router := &router{wifi: w}
		var radio radio = router
		w.radio.Store(&radio)
		return w, router
	}
	expect := func(w *Wifi, what, name, known string) {
		t.Helper()
		if state := w.state.Get(); state.Name != name || state.Known != known {
			t.Errorf("%s: in %q, knows %q", what, state.Name, state.Known)
		}
	}
	join := func(w *Wifi, name, password string) error {
		_, err := w.Join(background, &proto.JoinRequest{Name: name, Password: password})
		return err
	}
	w, router := start()
	if found, err := w.Scan(background, &emptypb.Empty{}); err != nil || !slices.Equal(found.Names, []string{"Home"}) {
		t.Errorf("found %v, %v", found, err)
	}
	if err := join(w, "Home", "password"); err != nil {
		t.Error(err)
	}
	expect(w, "joined", "Home", "Home")
	w.link(false)
	expect(w, "out of reach", "", "Home")
	w.link(true)
	expect(w, "near again", "Home", "Home")
	// it does not go back to the network it knows while a phone asks for another one
	router.during = func() {
		if err := w.rejoin(); err != nil {
			t.Error(err)
		}
	}
	if err := join(w, "Hidden", "wrong password"); err == nil || len(router.joined) != 2 {
		t.Errorf("joined %v, %v", router.joined, err)
	}
	router.during = nil
	expect(w, "refused", "", "Home")
	select {
	case <-w.again:
	default:
		t.Error("it waits before it goes back")
	}
	w, _ = start()
	expect(w, "after the power was off", "", "Home")
	if err := w.rejoin(); err != nil {
		t.Error(err)
	}
	expect(w, "by itself", "Home", "Home")
	if _, err := w.Forget(background, &emptypb.Empty{}); err != nil {
		t.Error(err)
	}
	expect(w, "forgotten", "", "")
	w, router = start()
	if err := w.rejoin(); err != nil || len(router.joined) > 0 {
		t.Errorf("it joined %v, %v", router.joined, err)
	}
}
