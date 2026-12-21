//go:build tamago

package update

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// install unpacks an update for the next start.
func (u *Update) install(r io.Reader) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	image := bufio.NewReader(z)
	if head, err := image.Peek(60); err != nil || string(head[56:]) != "ARM\x64" {
		return errors.New("this is not an update for stompi")
	}
	f, err := u.card.Create(incoming)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, image)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := u.card.Rename(incoming, ready); err != nil {
		return err
	}
	u.state.Change(func(n *proto.UpdateState) { n.Ready = true })
	return nil
}
