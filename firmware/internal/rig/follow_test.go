package rig

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func follower(t *testing.T, rig *Rig) proto.RigClient { return proto.NewRigClient(app(t, rig)) }

// app is one that is connected to a rig.
func app(t *testing.T, rig *Rig) *connect.Client {
	server, handler := connect.NewServer(), http.NewServeMux()
	proto.RegisterRigHandler(server, rig)
	proto.RegisterLooperHandler(server, rig.Looper())
	connecthttp.Mount(handler, server)
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return connect.NewClient(connecthttp.NewTransport(web.Client(), web.URL))
}

// The app hears of a change in a message that is small however long the chain
// and the library are.
func TestFollow(t *testing.T) {
	background, ok := context.Background(), check(t)
	rig, _, _ := open(t, t.TempDir())
	for range most {
		ok(rig.Add(background, &proto.AddRequest{Kind: "graphic-equalizer"}))
	}
	for place := range uint32(places) {
		ok(rig.Save(background, &proto.SaveRequest{Place: place, Name: "Some name"}))
	}
	client := follower(t, rig)
	context, stop := context.WithCancel(background)
	defer stop()

	chain, err := client.Follow(context, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if state, err := chain.Receive(); err != nil || !protobuf.Equal(state, rig.state.Get()) {
		t.Fatalf("first %v, %v", state, err)
	}
	ok(rig.Switch(background, &proto.SwitchRequest{Id: 3, On: false}))
	state, err := chain.Receive()
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range state.Chain {
		if full := block.Kind != ""; full != (block.Id == 3) {
			t.Errorf("after a switch of block 3 came %v", block)
		}
	}
	if size := protobuf.Size(state); len(state.Chain) != most || size > 300 {
		t.Errorf("%d blocks in %d bytes", len(state.Chain), size)
	}
	// a switch changes which knobs do anything, and the app hears of it at once
	ok(rig.Add(background, &proto.AddRequest{Kind: "wah", Replace: 3}))
	if _, err := chain.Receive(); err != nil {
		t.Fatal(err)
	}
	ok(rig.Set(background, &proto.SetRequest{Id: most + 1, Param: 2, Value: 100})) // which it does not hear of
	ok(rig.Set(background, &proto.SetRequest{Id: most + 1, Param: 0, Value: 2}))
	if state, err = chain.Receive(); err != nil {
		t.Fatal(err)
	}
	if block := state.Chain[find(state.Chain, most+1)]; len(block.Values) == 0 || block.Values[0] != 2 || block.Values[2] != 100 || !slices.Equal(block.Idle, []uint32{1, 5, 6, 7, 8}) {
		t.Errorf("a wah by its pedal: %v", block)
	}

	kept := version(rig.library.Get())
	library, err := client.FollowLibrary(context, &proto.FollowLibraryRequest{Version: kept})
	if err != nil {
		t.Fatal(err)
	}
	if first, err := library.Receive(); err != nil || !protobuf.Equal(first, &proto.LibraryChange{Version: kept}) {
		t.Fatalf("the app has it, but got %v, %v", first, err)
	}
	ok(rig.Save(background, &proto.SaveRequest{Place: 7, Name: "Other"}))
	change, err := library.Receive()
	if err != nil || change.Whole || len(change.Presets) != 1 || change.Presets[7].GetName() != "Other" ||
		change.Version != version(rig.library.Get()) {
		t.Errorf("after a name changed came %v, %v", change, err)
	}
	// a preset tells what its blocks look like: which of the cabinets, and whether they are on
	ok(rig.Add(background, &proto.AddRequest{Kind: "speaker-cabinet", Replace: 1}))
	last := most - 1 // each one was put before the others
	cabinet := rig.state.Get().Chain[last].Id
	ok(rig.Set(background, &proto.SetRequest{Id: cabinet, Param: 0, Value: 4}))
	ok(rig.Switch(background, &proto.SwitchRequest{Id: cabinet, On: false}))
	ok(rig.Save(background, &proto.SaveRequest{Place: 7, Name: "Other"}))
	if change, err = library.Receive(); err != nil || !protobuf.Equal(change.Presets[7].GetGear().GetLooks()[last], &proto.Look{Off: true, Choice: 4}) {
		t.Errorf("a preset with another cabinet: %v, %v", change, err)
	}
	other, err := client.FollowLibrary(context, &proto.FollowLibraryRequest{Version: kept})
	if err != nil {
		t.Fatal(err)
	}
	if whole, err := other.Receive(); err != nil || !whole.Whole || len(whole.Presets) != places {
		t.Errorf("for an app that has an older one came %v, %v", whole, err)
	}
}
