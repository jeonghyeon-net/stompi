package effect

import (
	"math"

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
		About: "Eighteen cabinets, and two microphones to move in front of them",
		New:   func() Block { return newSpeaker() },
		Parameters: []Parameter{
			switchKnob("type", "Speakers", 3, boxNames...),
			switchKnob("microphone", "Microphone", 0, microphoneNames...),
			percentKnob("position", "Position", 0, 40),
			{Name: "distance", Title: "Distance", Unit: "cm", Min: 1, Max: 100, Default: 3, Log: true},
			{Name: "angle", Title: "Angle", Unit: "°", Min: 0, Max: 60},
			percentKnob("drive", "Cone drive", 0, 5),
			percentKnob("room", "Room", 0, 15),
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 40, Max: 800, Default: 70, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 16000, Default: 9000, Log: true},
			levelParameter,
			switchKnob("second", "Second microphone", 0, append([]string{"off"}, microphoneNames...)...),
			percentKnob("second-position", "Second position", 0, 30).with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-distance", Title: "Second distance", Unit: "cm", Min: 1, Max: 100, Default: 17, Log: true}.with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-angle", Title: "Second angle", Unit: "°", Min: 0, Max: 60}.with("second", 1, 2, 3, 4, 5),
			Parameter{Name: "second-delay", Title: "Second delay", Unit: "ms", Min: 0, Max: 1}.with("second", 1, 2, 3, 4, 5),
			percentKnob("balance", "Balance", 0, 60).with("second", 1, 2, 3, 4, 5),
		}})
}

// speakerSetting is all that makes the response of the cabinet.
type speakerSetting struct {
	spots   [2]microphoneSpot
	balance float32 // of the second, from 0 to 1
	late    float32 // frames that the second hears later
}

// speakerDesign makes the response, a little of it in each block, so that a
// microphone can be dragged while other effects play.
type speakerDesign struct {
	speakerSetting // in work, or done
	microphones    [2]microphoneResponse
	minimum        *signal.Minimum
	spectrum       [signal.Bins][2]float32
	loud           guitarLoudness
	step           int // or 0 when there is no work
}

const (
	hearing  = 5               // the steps until a microphone is done,
	blending = 2*hearing + 8   // until both are blended
	blended  = signal.Bins / 8 // bins in each of those
	taps     = 1024            // of the response
	dragging = Rate / 100      // the frames in which it goes over to the next
)

// work does the next step, and is true after the last one.
func (d *speakerDesign) work(taps []float32) bool {
	step := d.step
	d.step++
	switch {
	case step < 2*hearing:
		d.hear(&d.microphones[step/hearing], d.spots[step/hearing], step%hearing)
	case step < blending:
		d.blend((step - 2*hearing) * blended)
	default:
		d.minimum.Response(taps, &d.spectrum, 1/d.loud.size())
		d.step = 0
	}
	return d.step == 0
}

func (d *speakerDesign) hear(microphone *microphoneResponse, spot microphoneSpot, step int) {
	if step == 0 && microphone.microphoneSpot == spot {
		d.step += hearing - 1
		return
	}
	microphone.microphoneSpot = spot
	if step < hearing-1 {
		microphone.hear(step)
	} else {
		d.minimum.Phases(&microphone.phases, &microphone.octaves)
	}
}

// blend adds up what the microphones hear, from a bin on. The further one hears the
// speaker later, and so they take from each other and add to each other, elsewhere at
// every place, as two real ones do.
func (d *speakerDesign) blend(from int) {
	if from == 0 {
		d.loud = guitarLoudness{}
	}
	to := from + blended
	if to == signal.Bins-1 {
		to++
	}
	first, second := &d.microphones[0], &d.microphones[1]
	late := d.late + (second.way-first.way)*(Rate/float32(speed))
	early := max(-late, 0)
	late = max(late, 0)
	if d.balance == 0 {
		early = 0
	}
	for bin := from; bin < to; bin++ {
		sum := first.at(bin, early)
		if d.balance > 0 {
			sum += complex(d.balance, 0) * (second.at(bin, late) - sum)
		}
		d.loud.add(bin, powerOf(sum))
		d.spectrum[bin] = [2]float32{real(sum), imag(sum)}
	}
}

// speakerCone is a speaker driven hard, for the level that it gets, so that a loud amp
// and a quiet guitar bend it alike. As the lows push it out of its magnet it gives
// less, and to one side, so that they growl through all it plays, and its paper barks.
// It stays as loud as it was.
type speakerCone struct {
	twice                       signal.Twice
	wide                        [2 * MaxFrames]float32
	push, levels, wanted, parts [MaxFrames]float32
	low1, low2, body, air, rest signal.OnePole
	heard, moved, before, after signal.Envelope
	drive                       signal.Smooth
	paper                       signal.SoftClip
	part, stroke, room          float32 // of the drive, and what it makes of the way and of the room for it
	ready                       bool
}

func (c *speakerCone) run(samples []float32, percent float32) {
	drive := percent / 100
	if !c.ready {
		c.low1, c.low2, c.body, c.air, c.rest, c.ready = pole(250, 1), pole(250, 1), pole(900, 1), pole(2000, 1), pole(30, 1), true
		c.heard.Times(0.02, 1.5)
		c.moved.Times(0.02, 1.5)
		c.before.Times(0.1, 0.1)
		c.after.Times(0.1, 0.1)
		c.drive.Value, c.paper = drive, signal.SoftClip{Up: 1, Down: 0.6}
	}
	for i, v := range samples {
		part := c.drive.Next(drive)
		if part != c.part || c.room == 0 {
			c.part, c.stroke, c.room = part, part*signal.Exp2(2*part), signal.Exp2(4.2-8*signal.Exp2(0.6*signal.Log2(part+1e-6)))
		}
		c.parts[i] = min(20*part, 1)
		low, _ := c.low1.Process(v)
		low, _ = c.low2.Process(low)
		out := c.stroke * low / squareRoot(c.moved.Next(low*low)+1e-8)
		held := 1 / signal.Root(out)
		level := squareRoot(c.heard.Next(v*v) + 1e-8)
		c.levels[i] = level * squareRoot(1+c.room*c.room)
		c.push[i] = 0.8 * part * out * held
		_, bark := c.body.Process(v)
		bark, _ = c.air.Process(bark)
		c.wanted[i] = c.before.Next(v*v) + 1e-8
		samples[i] = held * (v + 2*part*(1+part)*bark) / (level * c.room)
	}
	c.twice.Up(c.wide[:], samples)
	for i := range samples {
		for j, v := range c.wide[2*i : 2*i+2] {
			c.wide[2*i+j] = v + c.parts[i]*(c.paper.Process(v+c.push[i])-v)
		}
	}
	c.twice.Down(samples, c.wide[:])
	for i, v := range samples {
		_, v = c.rest.Process(v)
		v *= c.levels[i]
		samples[i] = v * squareRoot(c.wanted[i]/(c.after.Next(v*v)+1e-8))
	}
}

func squareRoot(v float32) float32 { return float32(math.Sqrt(float64(v))) }

// speakerRoom is the room that the cabinet stands in: its walls, one after another,
// and what rings between them.
type speakerRoom struct {
	walls *crowd
	tank  *tank
}

func newSpeakerRoom() *speakerRoom {
	return &speakerRoom{walls: newCrowd(12, 0.06), tank: newTank(17, 61)}
}

// add adds what comes back from the room, and takes the microphone away from the
// speaker. It stays about as loud on the way.
func (r *speakerRoom) add(samples []float32, room *signal.Smooth, wanted float32) {
	for len(samples) > 0 {
		var sides, early [2][slab]float32
		count := min(slab, len(samples))
		left, right := sides[0][:count], sides[1][:count]
		copy(left, samples)
		copy(right, samples)
		r.walls.turn(0.05 * Rate)
		r.walls.write(left, right, 0)
		r.walls.play(early[0][:count], early[1][:count], func(at float32) float32 { return 0.8 - 0.6*at })
		r.tank.play(left, right, tuning{size: 1, decay: 1, bass: 1.4, damp: 2400, depth: 5, rate: 0.6, blur: 0.6})
		for i := range count {
			part := room.Next(wanted)
			back := 0.18*(early[0][i]+early[1][i]) + 0.38*(left[i]+right[i])
			samples[i] = (1 + part*(1-part)) * ((1-0.85*part)*samples[i] + part*back)
		}
		samples = samples[count:]
	}
}

// speakerCabinet is the cone, what the microphones hear of it, and the room.
type speakerCabinet struct {
	cone      speakerCone
	design    speakerDesign
	response  *signal.Taps
	low, high section
	walls     *speakerRoom
	room      signal.Smooth
	level     signal.Smooth
	ready     bool
}

func newSpeaker() *speakerCabinet {
	return &speakerCabinet{design: speakerDesign{minimum: signal.NewMinimum()}, response: signal.NewTaps(taps), walls: newSpeakerRoom()}
}

func (s *speakerCabinet) Process(samples, knobs []float32, _ *Context) {
	box := choice(knobs[0], len(boxes))
	setting := speakerSetting{spots: [2]microphoneSpot{{box, choice(knobs[1], len(capsules)), knobs[2] / 100, knobs[3], knobs[4]}, s.design.spots[1]}}
	far := signal.Log2(knobs[3])
	if second := choice(knobs[10], len(capsules)+1); second > 0 {
		setting.spots[1] = microphoneSpot{box, second - 1, knobs[11] / 100, knobs[12], knobs[13]}
		setting.balance, setting.late = knobs[15]/100, knobs[14]*Rate/1000
		far += setting.balance * (signal.Log2(knobs[12]) - far)
	}
	// the further the microphones, the more they hear of the room
	room, level := min(knobs[6]/100*(0.8+0.2*far/3.3), 1), signal.Gain(knobs[9])
	if !s.ready {
		s.design.speakerSetting = setting
		for !s.design.work(s.response.Next()) {
		}
		s.response.Turn(0)
		s.ready, s.room.Value, s.level.Value = true, room, level
	}
	if !s.response.Turning() && (s.design.step > 0 || s.design.speakerSetting != setting) {
		if s.design.step == 0 {
			s.design.speakerSetting = setting
		}
		if s.design.work(s.response.Next()) {
			s.response.Turn(dragging)
		}
	}
	s.cone.run(samples, knobs[5])
	s.response.Process(samples)
	s.low.aim(signal.HighPass, knobs[7], math.Sqrt2/2, 0)
	s.high.aim(signal.LowPass, knobs[8], math.Sqrt2/2, 0)
	filtered(samples, &s.low, &s.high)
	s.walls.add(samples, &s.room, room)
	s.level.Scale(samples, level)
}
