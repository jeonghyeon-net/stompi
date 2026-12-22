package effect

import (
	"math"
	"math/cmplx"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

var (
	boxNames = []string{"1x8", "1x12 open", "2x12 closed", "4x12 bright", "1x15 bass", "8x10 bass",
		"1x10", "1x12 closed", "2x12 open", "2x12 alnico", "2x10 open", "4x10 open", "4x12 scooped", "4x12 vintage",
		"2x10 tweeter", "4x10 horn", "2x15 bass", "1x18 bass"}
	microphoneNames = []string{"dynamic", "condenser", "ribbon", "broadcast", "kick drum"}
)

func init() {
	register(&Kind{Name: "speaker-cabinet", Title: "Speaker Cabinet", Group: "cabinet",
		About: "Speakers, two microphones and a room to place freely",
		New:   func() Block { return newSpeaker() },
		Parameters: []Parameter{
			switchKnob("type", "Speakers", 3, boxNames...),
			switchKnob("microphone", "Microphone", 0, microphoneNames...),
			percentKnob("position", "Position", 0, 35),
			{Name: "distance", Title: "Distance", Unit: "cm", Min: 1, Max: 100, Default: 4, Log: true},
			{Name: "angle", Title: "Angle", Unit: "°", Min: 0, Max: 60},
			percentKnob("drive", "Cone drive", 0, 5),
			percentKnob("room", "Room", 0, 10),
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 40, Max: 800, Default: 70, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 16000, Default: 9000, Log: true},
			levelParameter,
			switchKnob("second", "Second microphone", 0, append([]string{"off"}, microphoneNames...)...),
			percentKnob("second-position", "Second position", 0, 0).with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-distance", Title: "Second distance", Unit: "cm", Min: 1, Max: 100, Default: 4, Log: true}.with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-angle", Title: "Second angle", Unit: "°", Min: 0, Max: 60}.with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-delay", Title: "Second delay", Unit: "ms", Min: 0, Max: 1}.with("second", 1, 2, 3, 4, 5),
			percentKnob("balance", "Balance", 0, 50).with("second", 1, 2, 3, 4, 5),
		}})
}

// speakerBell is a bell of a response.
type speakerBell struct{ frequency, quality, gain float64 }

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

// The bells bring each box, with a dynamic microphone close to the cone, to what
// was measured of real cabinets of its size. Saved sounds know them by their number.
var boxes = [...]speakerBox{
	{speakerBell{210, 0.9, 0}, [3]speakerBell{{130, 1, 3.1}, {340, 1, 7}, {1860, 1.3, 5.4}}, 2300, 2, 4000, 0, -5.8},
	{speakerBell{120, 1.2, 0}, [3]speakerBell{{120, 0.7, -9}, {440, 1.8, -1.5}, {2290, 0.8, -9}}, 1900, 2, 4500, 0, 2.9},
	{speakerBell{100, 0.6, 0}, [3]speakerBell{{100, 0.5, -9}, {790, 0.5, -8.9}, {1950, 1.8, -2.9}}, 2100, 2, 3810, 32, 7.2},
	{speakerBell{100, 0.6, 0}, [3]speakerBell{{120, 1.8, 3.7}, {550, 0.6, -2.2}, {1260, 1.3, -3.5}}, 1600, 2, 4800, 30, 0.2},
	{speakerBell{50, 1.1, 0}, [3]speakerBell{{80, 1.8, -3.1}, {280, 0.5, -6.4}, {3500, 0.5, -6.9}}, 1100, 3, 2810, 0, 3.0},
	{speakerBell{60, 1.6, 0}, [3]speakerBell{{170, 0.5, -3.8}, {440, 1.2, -4.4}, {2420, 0.5, -9}}, 1900, 2, 3740, 26, 1.4},
	{speakerBell{130, 1.1, 0}, [3]speakerBell{{400, 1.2, -5}, {1150, 1.2, 4.5}, {3300, 0.9, 6}}, 2300, 2, 4700, 0, -2.5},
	{speakerBell{120, 1.8, 0}, [3]speakerBell{{90, 1.8, -12}, {420, 0.5, -1.8}, {1640, 1.5, -12}}, 1700, 3, 3250, 0, -0.4},
	{speakerBell{50, 1, 0}, [3]speakerBell{{80, 0.9, -5.4}, {340, 1.4, 4}, {2190, 1.8, -12}}, 1800, 4, 4000, 34, -2.0},
	{speakerBell{40, 0.7, 0}, [3]speakerBell{{110, 0.7, -10.1}, {900, 0.6, -8.9}, {3600, 1.8, -8.1}}, 1500, 3, 3360, 32, 5.6},
	{speakerBell{70, 1.8, 0}, [3]speakerBell{{170, 1.2, -6.1}, {250, 0.8, 5.4}, {1370, 1.8, -5.4}}, 2300, 2, 5410, 28, -3.6},
	{speakerBell{100, 0.5, 0}, [3]speakerBell{{160, 1.1, -12}, {590, 1.8, -5.2}, {1650, 0.6, -10.1}}, 2600, 2, 5500, 28, 7.6},
	{speakerBell{90, 0.7, 0}, [3]speakerBell{{170, 1.8, -3.7}, {580, 1, -5.7}, {1310, 0.6, -11.5}}, 1700, 2, 3350, 30, 3.3},
	{speakerBell{80, 0.5, 0}, [3]speakerBell{{110, 1.8, -12}, {620, 1.8, -6}, {1610, 1, -12}}, 2300, 4, 3400, 30, 4.6},
	{speakerBell{90, 1.2, 0}, [3]speakerBell{{300, 1, 1.3}, {540, 1.4, -1.4}, {2320, 0.5, 3.3}}, 2600, 2, 10630, 27, -3.6},
	{speakerBell{70, 1.4, 0}, [3]speakerBell{{300, 0.5, 1.6}, {900, 0.5, -5.7}, {3830, 1.8, 4.7}}, 2300, 2, 10590, 27, -2.9},
	{speakerBell{50, 1.8, 0}, [3]speakerBell{{140, 0.5, 6.2}, {370, 0.9, -3}, {1820, 1.8, 7.1}}, 1200, 4, 4820, 42, -6.6},
	{speakerBell{40, 1.8, 0}, [3]speakerBell{{80, 1.7, 2.6}, {750, 1.2, -2.5}, {2830, 0.9, -9.2}}, 900, 2, 2550, 0, -2.5},
}

// capsule is a microphone: its bells, and how much closer lows swell.
type capsule struct {
	low, high speakerBell
	shelf     float64 // dB from 6 kHz up
	proximity float64
	trim      float32
}

// The boxes were measured with the first of them.
var capsules = [...]capsule{
	{speakerBell{250, 0.7, 0}, speakerBell{5000, 0.9, 0}, 0, 1, 0},
	{speakerBell{300, 0.5, -5}, speakerBell{4500, 0.8, -1}, 5, 0.4, 4},
	{speakerBell{200, 0.7, 4.5}, speakerBell{4000, 0.7, -7}, -9, 1.3, -3.5},
	{speakerBell{300, 0.6, 1}, speakerBell{3000, 0.6, -6}, 11, 0, 3},
	{speakerBell{100, 0.8, 3}, speakerBell{500, 0.6, -6.5}, 6, 0.9, 1.7},
}

// microphoneSpot is where the sound is caught: a box, a microphone and its place.
type microphoneSpot struct {
	box, capsule        int
	position, angle     float64 // from 0 to 1
	distance, low, high float64
	late                float64 // ms after a microphone that hears the speaker at once
}

// microphoneResponse is all that a spot does to the sound: filters, and the
// paths from the next speaker and from the floor, which come later.
type microphoneResponse struct {
	filters [19]signal.Section
	late    float32    // frames
	delay   [2]float32 // frames
	gain    [2]float32
	level   float32
}

// design works out the response of a spot: the box is a high pass with bells; the
// cone breaks up into rings, of which the microphone hears more or less from where
// it stands, and beams its highs to the front; and lows swell close to a microphone.
func (r *microphoneResponse) design(place microphoneSpot) {
	const flat = math.Sqrt2 / 2
	box, capsule := &boxes[place.box], &capsules[place.capsule]
	n := 0
	add := func(shape signal.Shape, frequency, quality, decibels float64) {
		r.filters[n].Set(shape.At(float32(frequency), float32(quality), float32(decibels)))
		n++
	}
	bell := func(speakerBell speakerBell) {
		add(signal.Bell, speakerBell.frequency, speakerBell.quality, speakerBell.gain)
	}
	add(signal.HighPass, box.resonance.frequency, box.resonance.quality, 0)
	for _, speakerBell := range box.body {
		bell(speakerBell)
	}
	for i := range 5 {
		ring := float64(i + 1)
		sign := 1 - 2*float64(i%2)
		bell(speakerBell{box.cone * math.Pow(ring, 0.7), 2.5 + ring, sign * box.rings * math.Cos(1.3*ring*place.position)})
	}
	add(signal.LowPass, box.edge, 1.2, 0)
	add(signal.LowPass, box.edge*1.25, 0.6, 0)
	bell(capsule.low)
	bell(capsule.high)
	add(signal.HighShelf, 6000, flat, capsule.shelf)
	add(signal.HighShelf, 3000, flat, 5-15*place.position)
	bell(speakerBell{5200 - 3200*place.angle, 0.9, -14 * place.angle})
	near := math.Log(place.distance/10) / math.Log(10) // -1 at 1 cm, 1 at 1 m
	add(signal.LowShelf, 200, flat, (1-10*near)*capsule.proximity)
	add(signal.HighPass, place.low, flat, 0)
	add(signal.LowPass, place.high, flat, 0)
	r.late = 0
	if place.late > 0 {
		r.late = max(1, float32(place.late*Rate/1000))
	}
	power := 1.0
	for i, way := range [2]float64{box.spread, 70} {
		r.delay[i], r.gain[i] = 1, 0
		if way > 0 {
			far := math.Hypot(place.distance, way)
			r.delay[i] = max(1, float32((far-place.distance)/34300*Rate))
			r.gain[i] = float32(0.6 * place.distance / far)
			power += float64(r.gain[i] * r.gain[i])
		}
	}
	r.level = signal.Gain(box.trim+capsule.trim) / float32(math.Sqrt(power))
}

// coloring is what a response makes of waves from 80 Hz to 5 kHz, each as strong as in a guitar.
type coloring [16]complex128

func (r *microphoneResponse) coloring() (all coloring) {
	for i := range all {
		frequency := 80 * math.Pow(62.5, float64(i)/float64(len(all)-1))
		turn := 2 * math.Pi * frequency / Rate
		wave := func(frames float32) complex128 { return cmplx.Rect(1, -turn*float64(frames)) }
		paths := 1 + complex(float64(r.gain[0]), 0)*wave(r.delay[0]) + complex(float64(r.gain[1]), 0)*wave(r.delay[1])
		strength := float64(r.level) / math.Hypot(1, frequency/1400)
		all[i] = complex(strength, 0) * wave(r.late) * paths * signal.Answer(cmplx.Rect(1, turn), r.filters[:])
	}
	return all
}

// match is the gain that makes a blend with another as loud as the first alone.
func (first *coloring) match(second *coloring, balance float32) float32 {
	var alone, both float64
	for i, v := range first {
		blend := v + complex(float64(balance), 0)*(second[i]-v)
		alone += real(v * cmplx.Conj(v))
		both += real(blend * cmplx.Conj(blend))
	}
	return float32(math.Sqrt(alone / both))
}

// microphone plays a sound through a response, and fades to another over 10 ms
// while both run, when the spot moves.
type microphone struct {
	spot      microphoneSpot
	now, next microphoneResponse
	past      *signal.Delay
	part      float32
	fresh     [MaxFrames]float32
}

func newMicrophone() *microphone { return &microphone{past: signal.NewDelay(256), part: 1} }

// forget has the next sound begin as the first did.
func (c *microphone) forget() {
	c.past.Clear()
	*c = microphone{past: c.past, part: 1}
}

func (c *microphone) run(samples []float32, place microphoneSpot) {
	if place != c.spot && c.part >= 1 {
		c.next = c.now
		c.next.design(place)
		if c.spot == (microphoneSpot{}) {
			c.now = c.next
		} else {
			c.part = 0
		}
		c.spot = place
	}
	fading := c.part < 1
	fresh := c.fresh[:len(samples)]
	for i, value := range samples {
		c.past.Write(value)
		if fading {
			fresh[i] = c.next.paths(value, c.past)
		}
		samples[i] = c.now.paths(value, c.past)
	}
	c.now.filter(samples)
	if !fading {
		return
	}
	c.next.filter(fresh)
	for i := range samples {
		c.part = min(c.part+1.0/fade, 1)
		samples[i] += curve(c.part) * (fresh[i] - samples[i])
	}
	if c.part >= 1 {
		c.now = c.next
	}
}

func (r *microphoneResponse) paths(value float32, past *signal.Delay) float32 {
	if r.late > 0 {
		value = past.Read(r.late)
	}
	for i, g := range r.gain {
		if g > 0 {
			value += g * past.Read(r.late+r.delay[i])
		}
	}
	return value * r.level
}

func (r *microphoneResponse) filter(samples []float32) {
	var all [len(r.filters)]*signal.Section
	for i := range all {
		all[i] = &r.filters[i]
	}
	signal.Filter(samples, all[:]...)
}

// speakerCone is a speaker driven hard: as the lows push it out of its magnet, it
// gives less, so that they growl through all it plays. What modulates is slow,
// so nothing folds back.
type speakerCone struct {
	low1, low2 signal.OnePole
	drive      signal.Smooth
	ready      bool
}

func (c *speakerCone) run(samples []float32, percent float32) {
	drive := percent * percent * 0.09
	if !c.ready {
		c.ready, c.drive.Value = true, drive
		c.low1.Tune(180)
		c.low2.Tune(180)
	}
	for i, v := range samples {
		low, _ := c.low1.Process(v)
		low, _ = c.low2.Process(low)
		d := c.drive.Next(drive)
		samples[i] = v * (1 + 0.001*d) / (1 + d*low*low)
	}
}

// speakerRoom is a small room: walls that scatter the sound, and eight delays that
// feed each other, whose highs die first.
type speakerRoom struct {
	scatter     *diffuser
	left, right [slab]float32
	lines       [8]*signal.Line
	back        [8]float32
	damp        [8]float32
}

func newSpeakerRoom() *speakerRoom {
	room := &speakerRoom{scatter: newDiffuser(12)}
	for i, milliseconds := range [8]float64{7.1, 9.7, 12.3, 15.1, 18.7, 22.3, 26.9, 31.3} {
		room.lines[i] = signal.NewLine(int(milliseconds * Rate / 1000))
	}
	return room
}

// add adds what comes back from the room.
func (c *speakerRoom) add(samples []float32, room *signal.Smooth, wanted float32) {
	for len(samples) > 0 {
		count := min(slab, len(samples))
		left, right := c.left[:count], c.right[:count]
		copy(left, samples)
		copy(right, samples)
		c.scatter.play(left, right, 0.6, 14)
		for i := range count {
			l, r := c.next(left[i], right[i])
			samples[i] += room.Next(wanted) * 0.6 * (l + r)
		}
		samples = samples[count:]
	}
}

// next returns what comes back from the left and from the right.
func (c *speakerRoom) next(left, right float32) (float32, float32) {
	back := &c.back
	backLeft, backRight := back[0]-back[2]+back[4]-back[6], back[1]-back[3]+back[5]-back[7]
	signal.Householder(back)
	in := [2]float32{left, right}
	for i := range back {
		c.damp[i] += 0.45 * (back[i] - c.damp[i])
		back[i] = c.lines[i].Process(in[i%2] + 0.78*c.damp[i])
	}
	return backLeft, backRight
}

// speakerCabinet has two microphones. However far they stand, both hear the speaker
// at the same moment, as players line them up, or one would hollow the other out:
// only a knob moves them apart.
type speakerCabinet struct {
	cone          speakerCone
	first, second *microphone
	place         microphoneSpot // of the second
	heard         [MaxFrames]float32
	walls         *speakerRoom
	spots         [2]microphoneSpot // that the colorings are of
	colorings     [2]coloring
	balance       signal.Smooth
	match         signal.Smooth
	room, level   signal.Smooth
	ready         bool
}

func newSpeaker() *speakerCabinet {
	return &speakerCabinet{first: newMicrophone(), second: newMicrophone(), walls: newSpeakerRoom(), match: signal.Smooth{Value: 1}}
}

func (s *speakerCabinet) Process(samples, knobs []float32, _ *Context) {
	spot := func(capsule int, position, distance, angle, late float32) microphoneSpot {
		return microphoneSpot{choice(knobs[0], len(boxes)), capsule, float64(position) / 100, float64(angle) / 60,
			float64(distance), float64(knobs[7]), float64(knobs[8]), float64(late)}
	}
	second, balance, far := choice(knobs[10], len(capsules)+1), float32(0), signal.Log2(knobs[3])
	if second > 0 {
		balance = knobs[15] / 100
		far += balance * (signal.Log2(knobs[12]) - far)
		s.place = spot(second-1, knobs[11], knobs[12], knobs[13], knobs[14])
	}
	// the further the microphones, the more they hear of the room
	room, level := knobs[6]/100*(0.7+0.3*far/3.3), signal.Gain(knobs[9])
	level /= float32(math.Sqrt(float64(1 + 6.5*room*room))) // the walls make it no louder
	if !s.ready {
		s.ready, s.balance.Value, s.room.Value, s.level.Value = true, balance, room, level
	}
	s.cone.run(samples, knobs[5])
	heard, both := s.heard[:len(samples)], second > 0 || s.balance.Value > 1e-4
	if both {
		copy(heard, samples)
	}
	s.first.run(samples, spot(choice(knobs[1], len(capsules)), knobs[2], knobs[3], knobs[4], 0))
	if both {
		s.second.run(heard, s.place)
		for i, microphone := range [2]*microphone{s.first, s.second} {
			if s.spots[i] != microphone.spot {
				s.spots[i], s.colorings[i] = microphone.spot, microphone.next.coloring()
			}
		}
		match := s.colorings[0].match(&s.colorings[1], balance)
		for i, v := range heard {
			samples[i] = s.match.Next(match) * (samples[i] + s.balance.Next(balance)*(v-samples[i]))
		}
	} else if s.balance.Value > 0 {
		s.balance.Value, s.match.Value = 0, 1
		s.second.forget()
	}
	s.walls.add(samples, &s.room, room)
	s.level.Scale(samples, level)
}
