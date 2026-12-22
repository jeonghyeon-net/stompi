package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

var (
	boxNames = []string{"1x8", "1x12 open", "2x12", "4x12 closed", "1x15", "8x10"}
	micNames = []string{"dynamic", "condenser", "ribbon"}
)

func init() {
	register(&Kind{Name: "speaker-cabinet", Title: "Speaker Cabinet", Group: "cabinet",
		About: "Speakers, a microphone and a room, to place as you like",
		New:   func() Block { return newSpeaker() },
		Params: []Param{
			switchKnob("type", "Speakers", 3, boxNames...),
			switchKnob("microphone", "Microphone", 0, micNames...),
			percentKnob("position", "Position", 0, 35),
			{Name: "distance", Title: "Distance", Unit: "cm", Min: 1, Max: 100, Default: 4, Log: true},
			{Name: "angle", Title: "Angle", Unit: "°", Min: 0, Max: 60},
			percentKnob("drive", "Cone drive", 0, 25),
			percentKnob("room", "Room", 0, 15),
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 40, Max: 800, Default: 70, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 16000, Default: 9000, Log: true},
			levelParam,
		}})
}

// speakerBell is a bell of a response.
type speakerBell struct{ hz, q, db float64 }

// speakerBox is a cabinet with its speakers.
type speakerBox struct {
	resonance speakerBell    // the lowest it plays, with its Q
	body      [3]speakerBell // of the box and the speakers in it
	cone      float64        // Hz from which the cone breaks up into rings
	rings     float64        // how much, in dB
	edge      float64        // Hz above which the cone gives up
	spread    float64        // cm to the next speaker, or 0
	trim      float32        // in dB, to be as loud as the others
}

var boxes = [...]speakerBox{
	{speakerBell{170, 1.3, 0}, [3]speakerBell{{380, 1.2, 6}, {900, 1, 4}, {1900, 1.5, 3}}, 2300, 6, 5600, 0, -5},
	{speakerBell{95, 0.9, 0}, [3]speakerBell{{140, 1.2, 3}, {420, 0.9, -6}, {2400, 1, 5}}, 1900, 5, 5400, 0, -4},
	{speakerBell{105, 0.9, 0}, [3]speakerBell{{190, 1, 3}, {750, 0.8, 5}, {3300, 1.2, 6}}, 2100, 5, 5700, 32, -5.5},
	{speakerBell{75, 1.4, 0}, [3]speakerBell{{115, 1.4, 5}, {400, 0.9, -4}, {2800, 1.1, 5}}, 1600, 5, 4600, 30, -4},
	{speakerBell{48, 1, 0}, [3]speakerBell{{85, 1.1, 5}, {750, 0.8, -5}, {1600, 1.2, 5}}, 1100, 5, 3000, 0, -1.5},
	{speakerBell{55, 0.8, 0}, [3]speakerBell{{170, 1, 4}, {350, 1.2, -3}, {1000, 0.8, 5}}, 1900, 6, 4000, 26, -4},
}

// capsule is a microphone: its bells, and how much closer lows swell.
type capsule struct {
	low, high speakerBell
	shelf     float64 // dB from 6 kHz up
	proximity float64
	trim      float32
}

var capsules = [...]capsule{
	{speakerBell{250, 0.7, -3}, speakerBell{5000, 0.9, 6}, -4, 1, 0},
	{speakerBell{90, 0.8, 2}, speakerBell{1200, 0.6, -4}, 9, 0.5, 3},
	{speakerBell{220, 0.7, 4}, speakerBell{3500, 0.6, -7}, -8, 1.5, 4.5},
}

// micSpot is where the sound is caught: a box, a microphone and its place.
type micSpot struct {
	box, capsule        int
	position, angle     float64 // from 0 to 1
	distance, low, high float64
}

// micResponse is all that a spot does to the sound: filters, and the paths from
// the next speaker and from the floor, which come later.
type micResponse struct {
	filters [19]signal.Section
	delay   [2]float32 // frames
	gain    [2]float32
	level   float32
}

// design works out the response of a spot by rules of thumb, not from
// measurements: the box is a high pass with bells; the cone breaks up into
// rings, of which the microphone hears more or less from where it stands,
// and beams its highs to the front; and lows swell close to a microphone.
func (r *micResponse) design(s micSpot) {
	const flat = math.Sqrt2 / 2
	b, m := &boxes[s.box], &capsules[s.capsule]
	n := 0
	add := func(shape signal.Shape, hz, q, db float64) {
		r.filters[n].Set(shape.At(float32(hz), float32(q), float32(db)))
		n++
	}
	bell := func(p speakerBell) { add(signal.Bell, p.hz, p.q, p.db) }
	add(signal.HighPass, b.resonance.hz, b.resonance.q, 0)
	for _, p := range b.body {
		bell(p)
	}
	for i := range 5 {
		ring := float64(i + 1)
		sign := 1 - 2*float64(i%2)
		bell(speakerBell{b.cone * math.Pow(ring, 0.7), 2.5 + ring, sign * b.rings * math.Cos(1.3*ring*s.position)})
	}
	add(signal.LowPass, b.edge, 1.2, 0)
	add(signal.LowPass, b.edge*1.25, 0.6, 0)
	bell(m.low)
	bell(m.high)
	add(signal.HighShelf, 6000, flat, m.shelf)
	add(signal.HighShelf, 1800, flat, 3-18*s.position)
	bell(speakerBell{5200 - 3200*s.angle, 0.9, -14 * s.angle})
	near := math.Log(s.distance/10) / math.Log(10) // -1 at 1 cm, 1 at 1 m
	add(signal.LowShelf, 200, flat, (-3-11*near)*m.proximity)
	add(signal.HighPass, s.low, flat, 0)
	add(signal.LowPass, s.high, flat, 0)
	r.level = signal.Gain(b.trim + m.trim)
	for i, way := range [2]float64{b.spread, 70} {
		r.delay[i], r.gain[i] = 1, 0
		if way > 0 {
			far := math.Hypot(s.distance, way)
			r.delay[i] = max(1, float32((far-s.distance)/34300*Rate))
			r.gain[i] = float32(0.9 * s.distance / far)
		}
	}
}

// microphone plays a sound through a response, and fades to another over 10 ms
// while both run, when the spot moves.
type microphone struct {
	spot      micSpot
	now, next micResponse
	past      *signal.Delay
	t         float32
	fresh     [MaxFrames]float32
}

func newMicrophone() *microphone { return &microphone{past: signal.NewDelay(256), t: 1} }

func (c *microphone) run(x []float32, s micSpot) {
	if s != c.spot && c.t >= 1 {
		c.next = c.now
		c.next.design(s)
		if c.spot == (micSpot{}) {
			c.now = c.next
		} else {
			c.t = 0
		}
		c.spot = s
	}
	fading := c.t < 1
	fresh := c.fresh[:len(x)]
	for i, v := range x {
		c.past.Write(v)
		if fading {
			fresh[i] = c.next.paths(v, c.past)
		}
		x[i] = c.now.paths(v, c.past)
	}
	c.now.filter(x)
	if !fading {
		return
	}
	c.next.filter(fresh)
	for i := range x {
		c.t = min(c.t+1.0/fade, 1)
		x[i] += curve(c.t) * (fresh[i] - x[i])
	}
	if c.t >= 1 {
		c.now = c.next
	}
}

func (r *micResponse) paths(v float32, past *signal.Delay) float32 {
	for i, g := range r.gain {
		if g > 0 {
			v += g * past.Read(r.delay[i])
		}
	}
	return v * r.level
}

func (r *micResponse) filter(x []float32) {
	var all [len(r.filters)]*signal.Section
	for i := range all {
		all[i] = &r.filters[i]
	}
	signal.Filter(x, all[:]...)
}

// speakerCone is a speaker driven hard: as the lows push it out of its magnet, it
// gives less, so that they growl through all it plays. What modulates is slow,
// so nothing folds back.
type speakerCone struct {
	low1, low2 signal.OnePole
	drive      signal.Smooth
	ready      bool
}

func (c *speakerCone) run(x []float32, percent float32) {
	drive := percent * percent * 0.06
	if !c.ready {
		c.ready, c.drive.Value = true, drive
		c.low1.Tune(180)
		c.low2.Tune(180)
	}
	for i, v := range x {
		low, _ := c.low1.Process(v)
		low, _ = c.low2.Process(low)
		d := c.drive.Next(drive)
		x[i] = v * (1 + 0.004*d) / (1 + d*low*low)
	}
}

// cabinetRoom is a small room: eight delays that feed each other, whose highs die
// first.
type cabinetRoom struct {
	lines [8]*signal.Line
	back  [8]float32
	damp  [8]float32
}

func newCabinetRoom() *cabinetRoom {
	c := &cabinetRoom{}
	for i, ms := range [8]float64{7.1, 9.7, 12.3, 15.1, 18.7, 22.3, 26.9, 31.3} {
		c.lines[i] = signal.NewLine(int(ms * Rate / 1000))
	}
	return c
}

// next returns what comes back from the left and from the right.
func (c *cabinetRoom) next(l, r float32) (float32, float32) {
	y := &c.back
	left, right := y[0]-y[2]+y[4]-y[6], y[1]-y[3]+y[5]-y[7]
	signal.Householder(y)
	in := [2]float32{l, r}
	for i := range y {
		c.damp[i] += 0.45 * (y[i] - c.damp[i])
		y[i] = c.lines[i].Process(in[i%2] + 0.78*c.damp[i])
	}
	return left, right
}

type speaker struct {
	cone        speakerCone
	microphone  *microphone
	walls       *cabinetRoom
	room, level signal.Smooth
	ready       bool
}

func newSpeaker() *speaker { return &speaker{microphone: newMicrophone(), walls: newCabinetRoom()} }

func (s *speaker) Process(x, p []float32, _ *Context) {
	// the further the microphone, the more it hears of the room
	room, level := p[6]/100*(0.7+0.3*signal.Log2(p[3])/3.3), signal.Gain(p[9])
	if !s.ready {
		s.ready, s.room.Value, s.level.Value = true, room, level
	}
	s.cone.run(x, p[5])
	s.microphone.run(x, micSpot{choice(p[0], len(boxes)), choice(p[1], len(capsules)), float64(p[2]) / 100, float64(p[4]) / 60,
		float64(p[3]), float64(p[7]), float64(p[8])})
	for i, v := range x {
		l, r := s.walls.next(v, v)
		x[i] = (v + s.room.Next(room)*0.5*(l+r)) * s.level.Next(level)
	}
}
