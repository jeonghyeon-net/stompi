//go:build tamago

package update

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

const releases = "https://github.com/jeonghyeon-net/stompi/releases/"

var web = http.Client{Timeout: 10 * time.Minute}

// Daily looks for a new release once a day, while the network is there. It waits
// up to an hour for a minute in which nobody plays.
func (u *Update) Daily(link *network.Interface, silence func() time.Duration) error {
	waited := 0
	for ; ; time.Sleep(time.Minute) {
		if link.Wait(time.Minute) != nil {
			continue
		}
		if waited++; waited < 60 && silence() < time.Minute {
			continue
		}
		waited = 0
		if _, err := u.Download(context.Background(), &proto.DownloadRequest{}); err != nil {
			log.Print(err)
			continue
		}
		time.Sleep(24 * time.Hour)
	}
}

// latest downloads the newest release, unless it runs already or did not work.
func (u *Update) latest() error {
	if err := network.SetClock("pool.ntp.org"); err != nil {
		return err
	}
	response, err := web.Head(releases + "latest")
	if err != nil {
		return err
	}
	response.Body.Close()
	latest := path.Base(response.Request.URL.Path) // it leads to releases/tag/…
	had, _ := u.database.Get("downloaded")
	if latest == u.state.Get().Version || latest == string(had) {
		return nil
	}
	if err := u.fetch(releases + "download/" + latest + "/stompi.update"); err != nil {
		return err
	}
	return u.database.Put("downloaded", []byte(latest))
}

func (u *Update) fetch(url string) error {
	response, err := web.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	return u.install(response.Body)
}
