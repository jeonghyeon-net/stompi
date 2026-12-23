// Package identity tells this pedal from others, and keeps its name.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"unicode"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

// longest is the longest name that fits into an advertisement, in bytes.
const longest = 29

// own begins the keys of what belongs to one pedal, and not to its card: how
// phones recognize it, its name, the phones and controllers it knows, and the
// update that it tried.
var own = []string{"key", "name", "phone/", "controller", "downloaded"}

type Identity struct {
	database *kv.DB
	state    *service.State[*proto.IdentityState]
}

// New finds out who the pedal is. That follows from the serial number of its
// board, so a card that was copied, or moved from another pedal, does not take
// the other one's identity along: what belonged to that is laid aside, for when
// the card comes back. A board without a number, 0, gets an identity by chance, or
// keeps the one that the card has.
func New(database *kv.DB, serial uint64) (*Identity, error) {
	before, err := database.Get("board")
	sum := sha256.Sum256(binary.BigEndian.AppendUint64([]byte("stompi"), serial))
	id := hex.EncodeToString(sum[:4])
	if serial == 0 {
		log.Print("identity: the board does not tell its serial number, so the card says who this pedal is")
		if id = string(before); err == kv.ErrNotFound {
			_, _ = rand.Read(sum[:]) // it never fails
			id = hex.EncodeToString(sum[:4])
		}
	}
	if err == nil && string(before) != id {
		err = change(database, string(before), id)
	} else if err == kv.ErrNotFound { // the card is new, or from when nobody asked
		err = database.Put("board", []byte(id))
	}
	if err != nil {
		return nil, err
	}
	identity := &Identity{database: database, state: service.NewState(&proto.IdentityState{Id: id})}
	name, err := database.Get("name")
	if err != nil && err != kv.ErrNotFound {
		return nil, err
	}
	identity.call(string(name))
	return identity, nil
}

// change lays aside what belongs to the board before, and takes up what this one
// had on the card, all at once.
func change(database *kv.DB, before, now string) error {
	var batch kv.Batch
	batch.Put("board", []byte(now))
	move := func(from, to string) error {
		for _, beginning := range own {
			for key := range database.Keys(from + beginning) {
				value, err := database.Get(key)
				if err != nil {
					return err
				}
				batch.Delete(key)
				batch.Put(to+strings.TrimPrefix(key, from), value)
			}
		}
		return nil
	}
	if err := errors.Join(move("", "board/"+before+"/"), move("board/"+now+"/", "")); err != nil {
		return err
	}
	return database.Write(&batch)
}

func (i *Identity) call(name string) {
	i.state.Change(func(state *proto.IdentityState) {
		if state.Name = name; name == "" {
			state.Name = "StomPi " + strings.ToUpper(state.Id[:4])
		}
	})
}

// Hostname is what the router calls the pedal.
func (i *Identity) Hostname() string { return "stompi-" + i.state.Get().Id[:4] }

// Get returns the identity now.
func (i *Identity) Get() *proto.IdentityState { return i.state.Get() }

// Follow calls tell with the identity now and after each change.
func (i *Identity) Follow(context context.Context, tell func(*proto.IdentityState) error) error {
	return i.state.Watch(context, tell)
}

func (i *Identity) Watch(context context.Context, _ *emptypb.Empty, stream proto.IdentityWatchServerStream) error {
	return i.state.Watch(context, stream.Send)
}

func (i *Identity) Rename(_ context.Context, request *proto.RenameRequest) (*emptypb.Empty, error) {
	name := strings.TrimSpace(request.Name)
	if len(name) > longest {
		return service.Answer(errors.New("the name is too long"))
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return service.Answer(errors.New("the name has a sign that cannot be shown"))
	}
	if err := i.database.Put("name", []byte(name)); err != nil {
		return service.Answer(err)
	}
	i.call(name)
	return service.Answer(nil)
}
