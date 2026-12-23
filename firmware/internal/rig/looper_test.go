package rig

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	"google.golang.org/protobuf/types/known/emptypb"
)

// gig is a pedal with a player, on a clock that goes with the sound.
type gig struct {
	*testing.T
	*Rig
	engine *effect.Engine
	now    time.Time
	frame  int
	loud   [2]float64 // at most, in the last stretch
	timers []timer
}

type timer struct {
	at time.Time
	do func()
}

func play(t *testing.T, kinds ...string) *gig {
	rig, engine, _ := board(t, kinds...)
	t.Cleanup(rig.later.Write)
	gig := &gig{T: t, Rig: rig, engine: engine, now: time.Now()}
	engine.Clock = func() time.Time { return gig.now }
	rig.after = func(wait time.Duration, do func()) { gig.timers = append(gig.timers, timer{gig.now.Add(wait), do}) }
	gig.like(func(settings *proto.LooperSettings) { settings.Start, settings.Bars = proto.LooperSettings_AT_ONCE, 0 })
	gig.play(0.5, 0)
	return gig
}

func (g *gig) like(change func(*proto.LooperSettings)) {
	g.Helper()
	settings := g.settingsOf(g.looper())
	change(settings)
	if _, err := g.Looper().Configure(context.Background(), settings); err != nil {
		g.Fatal(err)
	}
}

// play has a note sound for a while.
func (g *gig) play(seconds, level float64) {
	g.pass(seconds, func(frame int) float64 { return level * math.Sin(float64(frame)*0.05) })
}

// pass has a guitar play for a while, and gives what comes out at the left.
func (g *gig) pass(seconds float64, guitar func(frame int) float64) (heard []float64) {
	g.loud = [2]float64{}
	block := make([]int32, 2*effect.Frames)
	for range int(math.Round(seconds * effect.Rate / effect.Frames)) {
		for i := range effect.Frames {
			block[2*i] = int32(guitar(g.frame) * (1 << 31))
			g.frame++
		}
		g.engine.Run(block, func([]float32) {})
		for i, v := range block {
			v := float64(v) / (1 << 31)
			g.loud[i%2] = max(g.loud[i%2], math.Abs(v))
			if i%2 == 0 {
				heard = append(heard, v)
			}
		}
		g.now = g.now.Add(effect.Frames * time.Second / effect.Rate)
		waiting := g.timers
		g.timers = nil
		for _, timer := range waiting {
			if timer.at.After(g.now) {
				g.timers = append(g.timers, timer)
				continue
			}
			timer.do()
			settle(g.Rig)
		}
	}
	g.mu.Lock()
	g.lookAtLoopers()
	g.mu.Unlock()
	return heard
}

func (g *gig) send(source string, bytes ...byte) {
	arrival := arrival{source: source, at: g.now, message: midi.Message{Status: bytes[0]}}
	copy(arrival.message.Data[:], bytes[1:])
	g.obey(arrival)
}

func (g *gig) is(what string, mode proto.LooperState_Mode) *proto.LooperState {
	g.Helper()
	state := g.loopState.Get()
	if state.Mode != mode {
		g.Errorf("%s: the looper is %v, want %v", what, state.Mode, mode)
	}
	return state
}

// controller is a switch of one, which sends something when the foot comes and maybe when
// it goes.
type controller struct {
	name       string
	source     string
	press      proto.Control_Press
	learned    bool
	down, up   []byte
	alternates bool
	turned     bool
}

func (c *controller) come(g *gig) {
	if c.turned = !c.turned; c.alternates && !c.turned {
		g.send(c.source, c.up...)
		return
	}
	g.send(c.source, c.down...)
}

func (c *controller) go_(g *gig) {
	if c.up != nil && !c.alternates {
		g.send(c.source, c.up...)
	}
}

// One switch is enough for a session, whatever the controller sends, whatever it is
// connected to and whatever the feet have before them.
func TestLooperOneSwitch(t *testing.T) {
	for _, controller := range []*controller{
		{name: "learned, tells when the foot goes", source: "usb", press: proto.Control_HOLDS, learned: true, down: []byte{0xb0, 50, 127}, up: []byte{0xb0, 50, 0}},
		{name: "a note", source: "bluetooth", press: proto.Control_HOLDS, learned: true, down: []byte{0x92, 40, 9}, up: []byte{0x82, 40, 0}},
		{name: "learned, turns", source: "input", press: proto.Control_TURNS, learned: true, down: []byte{0xb0, 51, 127}, up: []byte{0xb0, 51, 0}, alternates: true},
		{name: "learned, repeats", source: "input", press: proto.Control_REPEATS, learned: true, down: []byte{0xb0, 52, 127}},
		{name: "a program", source: "bluetooth", press: proto.Control_REPEATS, learned: true, down: []byte{0xc0, 5}},
		{name: "as delivered", source: "usb", down: []byte{0xb0, 110, 127}, up: []byte{0xb0, 110, 0}},
		{name: "as delivered, repeats", source: "usb", down: []byte{0xb0, 110, 127}},
	} {
		for mode := range proto.Mode_name {
			for _, kinds := range [][]string{{"level"}, {"level", "looper", "level"}} {
				t.Run(controller.name, func(t *testing.T) { oneSwitch(t, controller, int(mode), kinds) })
			}
		}
	}
}

func oneSwitch(t *testing.T, controller *controller, mode int, kinds []string) {
	context, ok := context.Background(), check(t)
	g := play(t, kinds...)
	controller.turned = false
	if controller.learned {
		control := &proto.Control{Target: target(proto.Target_LOOP, 0), Press: controller.press, Pressed: 127,
			Triggers: []*proto.Trigger{{Sort: proto.Trigger_CONTROL_CHANGE, Number: uint32(controller.down[1])}}}
		switch controller.down[0] & 0xf0 {
		case noteOn:
			control.Triggers[0].Sort = proto.Trigger_NOTE
		case programChange:
			control.Triggers[0].Sort = proto.Trigger_PROGRAM_CHANGE
			control.Pressed = 0
		}
		ok(g.Configure(context, &proto.Controls{Controls: []*proto.Control{control}, Hold: true}))
	}
	ok(g.Do(context, target(proto.Target_SET_MODE, mode)))
	press := func(level float64) { // for a tenth of a second
		controller.come(g)
		g.play(0.1, level)
		controller.go_(g)
	}
	twice := func() { press(0); g.play(0.1, 0); press(0) }
	hold := func() { controller.come(g); g.play(1.1, 0); controller.go_(g) }
	g.like(func(settings *proto.LooperSettings) { settings.Start = proto.LooperSettings_COUNTED })
	press(0)
	if state := g.is("press", proto.LooperState_COUNTING); state.Position > -1.8 || state.Beat != 0.5 {
		t.Errorf("counting in: %v", state)
	}
	g.play(2, 0.1)
	g.is("after the bar", proto.LooperState_RECORDING)
	g.play(1.9, 0.1)
	press(0)
	if state := g.is("press", proto.LooperState_PLAYING); state.Length < 1.95 || state.Length > 2.05 {
		t.Errorf("recorded: %v", state)
	}
	if g.play(1, 0); g.loud[0] < 0.09 || g.loud[0] > 0.11 {
		t.Errorf("the loop plays at %.2f", g.loud[0])
	}
	press(0)
	// another note, as the same one may be silent together with the loop
	g.pass(2, func(frame int) float64 { return 0.1 * math.Sin(float64(frame)*0.07) })
	g.is("press", proto.LooperState_OVERDUBBING)
	press(0)
	if g.play(1, 0); g.is("press", proto.LooperState_PLAYING).Layers != 1 || g.loud[0] < 0.12 {
		t.Errorf("overdubbed: %v, as loud as %.2f", g.loopState.Get(), g.loud[0])
	}
	if controller.up != nil && !controller.alternates {
		hold()
		if g.play(1, 0); g.is("held", proto.LooperState_PLAYING).Layers != 0 || g.loud[0] > 0.11 {
			t.Errorf("undone: %v, as loud as %.2f", g.loopState.Get(), g.loud[0])
		}
		hold()
		if g.play(1, 0); g.is("held again", proto.LooperState_PLAYING).Layers != 1 || g.loud[0] < 0.12 {
			t.Errorf("back: %v, as loud as %.2f", g.loopState.Get(), g.loud[0])
		}
	}
	twice()
	if state := g.is("pressed twice", proto.LooperState_STOPPED); state.Layers != 1 {
		t.Errorf("stopped: %v", state)
	}
	if g.play(1, 0); g.loud[0] > 1e-6 {
		t.Errorf("stopped, it is as loud as %.3f", g.loud[0])
	}
	press(0)
	g.play(1, 0)
	g.is("press", proto.LooperState_PLAYING)
	twice()
	g.play(1, 0)
	if controller.up != nil && !controller.alternates {
		hold()
	} else {
		twice()
	}
	g.is("cleared", proto.LooperState_EMPTY)
	if g.pedal.Bypassed() {
		t.Error("the bypass was switched")
	}
}

// The pedal has a mode for the looper, which only those go through who use it.
func TestLooperMode(t *testing.T) {
	context, ok := context.Background(), check(t)
	g := play(t, "level")
	next := func(want proto.Mode) {
		t.Helper()
		if ok(g.Do(context, target(proto.Target_NEXT_MODE, 0))); g.mode != want {
			t.Errorf("the next mode is %v, want %v", g.mode, want)
		}
	}
	next(proto.Mode_STOMP)
	next(proto.Mode_SCENE)
	next(proto.Mode_PRESET)
	ok(g.Do(context, target(proto.Target_LOOP, 0)))
	next(proto.Mode_STOMP)
	next(proto.Mode_SCENE)
	next(proto.Mode_LOOPER)
	for count, want := range map[uint32][]string{1: {"Looper"}, 2: {"Looper", "Undo"}, 4: {"Looper", "Play", "Clear", "Undo"},
		10: {"Looper", "Play", "Clear", "Once", "Half speed", "Reverse", "Tap tempo", "Undo", "", ""}} {
		ok(g.Configure(context, &proto.Controls{Switches: count, Hold: true}))
		var names []string
		for _, drawn := range g.state.Get().Stage.Switches {
			names = append(names, drawn.Name)
		}
		if !slices.Equal(names, want) {
			t.Errorf("%d switches are %q", count, names)
		}
	}
	ok(g.Configure(context, &proto.Controls{Switches: 4, Hold: true}))
	g.play(1, 0.1)
	press := func(number byte, seconds float64) {
		g.send("usb", 0xb0, 80+number, 127)
		g.play(seconds, 0)
		g.send("usb", 0xb0, 80+number, 0)
		g.play(0.02, 0)
	}
	g.is("before", proto.LooperState_RECORDING)
	press(0, 0.1)
	g.is("the first", proto.LooperState_PLAYING)
	press(1, 0.1)
	g.is("the second", proto.LooperState_STOPPED)
	press(1, 0.1)
	g.play(0.5, 0)
	press(0, 0.1)
	g.play(1, 0.1)
	press(0, 0.1)
	press(3, 0.1)
	if state := g.is("the last", proto.LooperState_PLAYING); state.Undone != 1 {
		t.Errorf("undone: %v", state)
	}
	press(3, 0.6)
	if g.mode != proto.Mode_PRESET {
		t.Errorf("the last one held leads to %v", g.mode)
	}
	if state := g.is("in another mode", proto.LooperState_PLAYING); state.Undone != 1 {
		t.Errorf("it also did %v", state)
	}
}

// With "hold" on, a switch that works the looper acts when the foot comes.
func TestLooperDoesNotWait(t *testing.T) {
	context, ok := context.Background(), check(t)
	g := play(t, "level", "looper")
	ok(g.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	ok(g.Configure(context, &proto.Controls{Hold: true}))
	bind(t, g.Rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{target(proto.Target_LOOP_RECORD, 0)}})
	g.send("usb", 0xb0, 80, 127)
	g.play(0.3, 0)
	g.is("the foot is still there", proto.LooperState_RECORDING)
}

// The numbers of more switches, as delivered.
func TestLooperByFoot(t *testing.T) {
	g := play(t, "level", "looper")
	for i, step := range []struct {
		number         byte
		want           proto.LooperState_Mode
		layers, undone uint32
	}{{112, proto.LooperState_RECORDING, 0, 0}, {112, proto.LooperState_PLAYING, 0, 0}, {112, proto.LooperState_OVERDUBBING, 1, 0}, {111, proto.LooperState_STOPPED, 1, 0}, {111, proto.LooperState_PLAYING, 1, 0}, {114, proto.LooperState_PLAYING, 0, 1},
		{114, proto.LooperState_PLAYING, 0, 1}, {115, proto.LooperState_PLAYING, 1, 0}, {115, proto.LooperState_PLAYING, 1, 0}, {113, proto.LooperState_EMPTY, 0, 0}, {114, proto.LooperState_STOPPED, 1, 0}, {113, proto.LooperState_EMPTY, 0, 0},
		{112, proto.LooperState_RECORDING, 0, 0}, {111, proto.LooperState_PLAYING, 0, 0}, {111, proto.LooperState_STOPPED, 0, 0}, {112, proto.LooperState_OVERDUBBING, 1, 0}} {
		g.send("usb", 0xb0, step.number, 127)
		g.play(0.05, 0.1)
		g.send("usb", 0xb0, step.number, 0)
		g.play(0.9, 0.1)
		if state := g.loopState.Get(); state.Mode != step.want || state.Layers != step.layers || state.Undone != step.undone {
			t.Errorf("%d: %d leads to %v", i, step.number, state)
		}
	}
	g.send("usb", 0xb0, 110, 127) // one that never tells that the foot went is not held
	g.play(1.5, 0)
	if state := g.is("a switch that turns", proto.LooperState_PLAYING); state.Undone != 0 {
		t.Errorf("a switch that turns undoes: %v", state)
	}
}

// The button of the pedal works the looper for those who want that.
func TestLooperByTheButton(t *testing.T) {
	g := play(t, "level")
	if g.Push(true, g.now) || g.Push(false, g.now) {
		t.Error("the button works the looper though nobody asked for it")
	}
	g.like(func(settings *proto.LooperSettings) { settings.Button = true })
	press := func(seconds float64) {
		if !g.Push(true, g.now) {
			t.Error("the button does not work the looper")
		}
		g.play(seconds, 0.1)
		g.Push(false, g.now)
		g.play(0.9, 0.1)
	}
	press(0.1)
	g.is("press", proto.LooperState_RECORDING)
	press(0.1)
	g.is("press", proto.LooperState_PLAYING)
	press(0.1)
	g.is("press", proto.LooperState_OVERDUBBING)
	press(0.1)
	press(1.2)
	if state := g.is("held", proto.LooperState_PLAYING); state.Undone != 1 {
		t.Errorf("held: %v", state)
	}
}

// The loop goes on through all presets, and the board and the app see what it does.
func TestLoop(t *testing.T) {
	context, ok := context.Background(), check(t)
	g := play(t, "level", "looper")
	ok(g.Save(context, &proto.SaveRequest{Place: 0, Name: "With a looper"}))
	ok(g.Add(context, &proto.AddRequest{Kind: "ping-pong"})) // from here on in stereo
	ok(g.Save(context, &proto.SaveRequest{Place: 1, Name: "With another"}))
	presets(t, g.Rig, 2)
	ok(g.Load(context, &proto.PresetRequest{Place: 0}))
	g.play(1, 0)
	press := func(number byte) { g.send("usb", 0xb0, number, 127) }
	loop := func() *proto.Block { return g.state.Get().Chain[find(g.state.Get().Chain, g.looper().ID)] }

	press(111)
	if g.play(0.1, 0); loop().Values[0] != 0 {
		t.Error("an empty looper says that it plays")
	}
	press(112)
	if g.play(1, 0.2); loop().Loop.GetSeconds() != 0 || loop().Values[0] != 1 {
		t.Errorf("while the first is recorded: %v", loop())
	}
	press(112)
	if g.play(0.1, 0); math.Abs(float64(loop().Loop.GetSeconds())-1) > 0.01 || loop().Loop.Layered || loop().Values[0] != 2 {
		t.Errorf("after a second there is %v", loop())
	}
	if g.state.Get().Changed {
		t.Error("who plays a loop changes the preset")
	}
	ok(g.Set(context, &proto.SetRequest{Id: g.looper().ID, Value: 3})) // as an older app does
	if g.play(1, 0.2); !loop().Loop.Layered || loop().Loop.Undone || loop().Values[0] != 3 {
		t.Errorf("after an overdub there is %v", loop())
	}
	ok(g.Set(context, &proto.SetRequest{Id: g.looper().ID, Value: 2}))
	ok(g.Do(context, target(proto.Target_LOOP_UNDO, 0)))
	g.play(0.1, 0)
	if g.play(1, 0); !loop().Loop.Undone || g.loud[0] < 0.15 || g.loud[0] > 0.25 {
		t.Errorf("undone there is %v, as loud as %.2f", loop(), g.loud[0])
	}
	ok(g.Do(context, target(proto.Target_LOOP_UNDO, 0)))
	g.play(0.1, 0)
	if g.play(1, 0); loop().Loop.Undone || g.loud[0] < 0.21 {
		t.Errorf("back again there is %v, as loud as %.2f", loop(), g.loud[0])
	}
	for _, place := range []uint32{1, 0, 2, 1, 0} {
		ok(g.Load(context, &proto.PresetRequest{Place: place}))
		g.play(0.3, 0)
		g.play(1, 0)
		if g.loud[0] < 0.21 || g.loud[1] < 0.21 {
			t.Errorf("preset %d: as loud as %.2f", place, g.loud)
		}
		g.is("after a preset", proto.LooperState_PLAYING)
	}
	ok(g.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}}}))
	ok(g.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	ok(g.Switch(context, &proto.SwitchRequest{Id: 1}))
	if g.play(1, 0); g.loud[0] < 0.21 {
		t.Errorf("in another scene it is as loud as %.2f", g.loud[0])
	}
	was := g.loud[0]
	ok(g.Remove(context, &proto.BlockRequest{Id: g.looper().ID}))
	g.play(0.1, 0)
	if g.play(1, 0); math.Abs(g.loud[0]-was) > 0.01 {
		t.Errorf("without a block it is as loud as %.2f, before %.2f", g.loud[0], was)
	}
	ok(g.Add(context, &proto.AddRequest{Kind: "looper", Place: 9}))
	ok(g.Add(context, &proto.AddRequest{Kind: "looper", Place: 9})) // this one has a tape of its own
	g.play(0.1, 0)
	if g.play(1, 0); math.Abs(g.loud[0]-was) > 0.01 {
		t.Errorf("with two blocks it is as loud as %.2f, before %.2f", g.loud[0], was)
	}
	ok(g.Save(context, &proto.SaveRequest{Place: 1, Name: "With another"}))
	if slices.ContainsFunc(g.presets[1].Chain, func(block *proto.Block) bool { return block.Loop != nil }) {
		t.Error("a preset keeps the loop")
	}
	press(113)
	g.play(0.1, 0)
	press(112)
	g.play(121, 0.1)
	if state := g.is("after two minutes", proto.LooperState_PLAYING); state.Length != 120 {
		t.Errorf("the longest loop: %v", state)
	}
}

// What the player likes is there after the power was off, and wrong values are not taken.
func TestLooperSettings(t *testing.T) {
	folder := t.TempDir()
	rig, engine, _ := open(t, folder)
	if liked := rig.liked; liked.Start != proto.LooperSettings_COUNTED || liked.Bars != 4 || liked.Count != 1 || liked.Click != proto.LooperSettings_COUNT {
		t.Errorf("as delivered: %v", liked)
	}
	want := &proto.LooperSettings{Start: proto.LooperSettings_PLAYED, Count: 2, Bars: 4, Beats: 3, Overdubs: true, ClickLevel: -6, Threshold: -33, Fade: 2, Level: -3, Feedback: 90, Half: true}
	if _, err := rig.Looper().Configure(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	if got := rig.loopState.Get().Settings; got.String() != want.String() {
		t.Errorf("the app hears of %v", got)
	}
	rig.later.Write()
	rig, _, _ = open(t, folder)
	if got := rig.settingsOf(rig.looper()); got.String() != want.String() {
		t.Errorf("after the start: %v", got)
	}
	if _, err := rig.Looper().Configure(context.Background(), &proto.LooperSettings{Fade: float32(math.NaN())}); err == nil {
		t.Error("took what is not a number")
	}
	if _, err := rig.Looper().Configure(context.Background(), &proto.LooperSettings{Beats: 99, Bars: 1 << 30, Threshold: 99, Level: 99}); err != nil || rig.liked.Beats != 7 || rig.liked.Bars != 64 || rig.liked.Threshold != -20 || rig.liked.Level != 6 {
		t.Errorf("took %v, %v", rig.liked, err)
	}
	_ = engine
}

// The app hears at once what the looper does, whoever pressed.
func TestWatchLooper(t *testing.T) {
	g := play(t, "level")
	context, stop := context.WithCancel(context.Background())
	defer stop()
	client := proto.NewLooperClient(app(t, g.Rig))
	stream, err := client.Watch(context, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	next := func(want proto.LooperState_Mode) *proto.LooperState {
		for {
			state, err := stream.Receive()
			if err != nil {
				t.Fatalf("no %v: %v", want, err)
			}
			if state.Mode == want {
				return state
			}
		}
	}
	next(proto.LooperState_EMPTY)
	settings := g.settingsOf(g.looper())
	settings.Start, settings.Count, settings.Bars = proto.LooperSettings_COUNTED, 2, 1
	if _, err := client.Configure(context, settings); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Do(context, target(proto.Target_LOOP, 0)); err != nil {
		t.Fatal(err)
	}
	g.play(0.01, 0)
	if state := next(proto.LooperState_COUNTING); state.Position > -3.9 || state.Settings.Count != 2 {
		t.Errorf("counting: %v", state)
	}
	g.play(4.1, 0.1)
	if state := next(proto.LooperState_RECORDING); state.Length != 2 {
		t.Errorf("recording: %v", state)
	}
	g.play(2, 0.1)
	next(proto.LooperState_PLAYING)
}

// The echoes of a preset ring on over the next one, at the tempo that they had.
func TestEchoesOverPresets(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := board(t, "level")
	block := rig.state.Get().Chain[0]
	ok(rig.Set(context, &proto.SetRequest{Id: block.Id, Value: -60}))
	ok(rig.SetTempo(context, &proto.SetTempoRequest{Tempo: 200}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "Silent and fast"}))
	ok(rig.Remove(context, &proto.BlockRequest{Id: block.Id}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "delay"}))
	block = rig.state.Get().Chain[0]
	ok(rig.Set(context, &proto.SetRequest{Id: block.Id, Param: 1, Value: 5})) // a beat
	ok(rig.SetTempo(context, &proto.SetTempoRequest{Tempo: 120}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "Echoes"}))

	run(engine, 750)
	frames := make([]int32, 2*effect.Frames)
	for i := range effect.Frames {
		frames[2*i] = int32(0.5 * math.Sin(float64(i)*0.2) * (1 << 31))
	}
	engine.Run(frames, func([]float32) {})
	run(engine, 10)
	ok(rig.Load(context, &proto.PresetRequest{Place: 1}))
	var loudest int32
	at := 0
	for i := range 1000 {
		frames := make([]int32, 2*effect.Frames)
		if engine.Run(frames, func([]float32) {}); slices.Max(frames) > loudest {
			loudest, at = slices.Max(frames), i
		}
	}
	// half a second after the stroke, less what went by since then
	if seconds := float64(at*effect.Frames)/effect.Rate + 0.013; loudest < 1<<27 || math.Abs(seconds-0.5) > 0.01 {
		t.Errorf("an echo of %.3f after %.3f s", float64(loudest)/(1<<31), seconds)
	}
}

// A loop plays on without a click over the echoes of the preset before, wherever the looper
// and the delay are in both.
func TestLoopOverEchoes(t *testing.T) {
	context, ok := context.Background(), check(t)
	g := play(t)
	boards := [][]string{{"looper", "delay"}, {"delay", "looper", "level"}, {"delay"}, {"level"}}
	for place, kinds := range boards {
		for _, block := range g.state.Get().Chain {
			ok(g.Remove(context, &proto.BlockRequest{Id: block.Id}))
		}
		for at, kind := range kinds {
			ok(g.Add(context, &proto.AddRequest{Kind: kind, Place: uint32(at)}))
		}
		ok(g.Save(context, &proto.SaveRequest{Place: uint32(place), Name: "Board"}))
	}
	g.send("usb", 0xb0, 112, 127)
	g.play(1, 0.2)
	g.send("usb", 0xb0, 112, 127)
	jump := func(heard []float64) (most float64) {
		for i := range heard[1:] {
			most = max(most, math.Abs(heard[i+1]-heard[i]))
		}
		return most
	}
	for from := range boards {
		for to := range boards {
			ok(g.Load(context, &proto.PresetRequest{Place: uint32(from)}))
			g.play(1, 0)
			before := jump(g.pass(1, func(int) float64 { return 0 }))
			ok(g.Load(context, &proto.PresetRequest{Place: uint32(to)}))
			if after := jump(g.pass(1, func(int) float64 { return 0 })); after > 2*before {
				t.Errorf("from %v to %v: a jump of %.4f, before %.4f", boards[from], boards[to], after, before)
			}
			if g.play(0.5, 0); g.loud[0] < 0.15 {
				t.Errorf("from %v to %v: as loud as %.2f", boards[from], boards[to], g.loud[0])
			}
			g.is("after a preset", proto.LooperState_PLAYING)
		}
	}
	before := jump(g.pass(1, func(int) float64 { return 0 }))
	ok(g.Add(context, &proto.AddRequest{Kind: "looper"}))
	if after := jump(g.pass(1, func(int) float64 { return 0 })); after > 2*before {
		t.Errorf("as a looper comes to the board: a jump of %.4f, before %.4f", after, before)
	}
	ok(g.Remove(context, &proto.BlockRequest{Id: g.looper().ID}))
	if after := jump(g.pass(1, func(int) float64 { return 0 })); after > 2*before {
		t.Errorf("as it leaves the board: a jump of %.4f, before %.4f", after, before)
	}
}
