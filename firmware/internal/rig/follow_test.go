package rig

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The app hears of a change in a message that is small however long the chain
// and the library are.
func TestFollow(t *testing.T) {
	background, ok := context.Background(), check(t)
	r, _, _ := open(t, t.TempDir())
	for range most {
		ok(r.Add(background, &proto.AddRequest{Kind: "graphic-equalizer"}))
	}
	for place := range uint32(places) {
		ok(r.Save(background, &proto.SaveRequest{Place: place, Name: "Some name"}))
	}
	server, handler := connect.NewServer(), http.NewServeMux()
	proto.RegisterRigHandler(server, r)
	connecthttp.Mount(handler, server)
	web := httptest.NewServer(handler)
	defer web.Close()
	client := proto.NewRigClient(connect.NewClient(connecthttp.NewTransport(web.Client(), web.URL)))
	context, stop := context.WithCancel(background)
	defer stop()

	chain, err := client.Follow(context, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if state, err := chain.Receive(); err != nil || !protobuf.Equal(state, r.state.Get()) {
		t.Fatalf("first %v, %v", state, err)
	}
	ok(r.Switch(background, &proto.SwitchRequest{Id: 3, On: false}))
	state, err := chain.Receive()
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range state.Chain {
		if full := block.Kind != ""; full != (block.Id == 3) {
			t.Errorf("after a switch of block 3 came %v", block)
		}
	}
	if size := protobuf.Size(state); len(state.Chain) != most || size > 150 {
		t.Errorf("%d blocks in %d bytes", len(state.Chain), size)
	}

	kept := version(r.library.Get())
	library, err := client.FollowLibrary(context, &proto.FollowLibraryRequest{Version: kept})
	if err != nil {
		t.Fatal(err)
	}
	if first, err := library.Receive(); err != nil || !protobuf.Equal(first, &proto.LibraryChange{Version: kept}) {
		t.Fatalf("the app has it, but got %v, %v", first, err)
	}
	ok(r.Save(background, &proto.SaveRequest{Place: 7, Name: "Other"}))
	change, err := library.Receive()
	if err != nil || change.Whole || len(change.Presets) != 1 || change.Presets[7].GetName() != "Other" ||
		change.Version != version(r.library.Get()) {
		t.Errorf("after a name changed came %v, %v", change, err)
	}
	other, err := client.FollowLibrary(context, &proto.FollowLibraryRequest{Version: kept})
	if err != nil {
		t.Fatal(err)
	}
	if whole, err := other.Receive(); err != nil || !whole.Whole || len(whole.Presets) != places {
		t.Errorf("for an app that has an older one came %v, %v", whole, err)
	}
}
