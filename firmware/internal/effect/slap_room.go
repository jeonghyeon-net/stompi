package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("slap-room", "Slap Room", "A hard slap off the far wall that flutters between the tiles", -15.2, newSlapRoom,
		Parameter{Name: "time", Title: "Back wall", Unit: "ms", Min: 40, Max: 320, Default: 170, Log: true},
		percentKnob("slap", "Slap", 0, 100),
		percentKnob("again", "Second slap", 0, 50),
		percentKnob("tiles", "Tiles", 0, 80),
		secondsKnob("decay", "Decay", 0.1, 5, 0.5),
		lowKnob(250), highKnob(12000, 7000), mixKnob(72))
}

// slapRoom is a hallway or a tiled room with a loudspeaker at one end and a
// microphone at the other, as studios used for the first echoes on records: the
// far wall throws the sound back once, hard and a little dull, and a short, bright
// room rings around it. Between the tiles at its sides the slap flutters on.
type slapRoom struct {
	wall   [2]*signal.Ring
	at     float32
	dull   [2]float32
	near   *diffuser
	first  *diffuser
	tank   *tank
	levels [3]float32
	tiles  [2]*signal.Ring // between which it flutters
	bright [2]signal.OnePole
	thin   [2]signal.OnePole
	even   *steadier
}

var slapRoomTiles = [2]int{Rate * 21 / 1000, Rate * 25 / 1000}

func newSlapRoom() space {
	room := &slapRoom{near: newDiffuser(2.4), first: newDiffuser(9), tank: newTank(7, 29), even: newSteadier(0, 7)}
	for side := range room.wall {
		room.wall[side], room.tiles[side] = signal.NewRing(0.7*Rate), signal.NewRing(slapRoomTiles[1])
		room.bright[side].Tune(6000)
		room.thin[side].Tune(700)
	}
	return room
}

func (r *slapRoom) steadied() *steadier { return r.even }

// color is the glare of the tiles.
func (r *slapRoom) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(350, 0.7, -2), signal.Bell.At(1400, 0.8, 5)}
}

func (r *slapRoom) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	to := knobs[0] * Rate / 1000
	if r.at == 0 {
		r.at = to
	}
	to = r.at + min(max(0.03*(to-r.at), -8), 8)
	tiles := knobs[3] / 100
	r.wall[0].Write(left)
	r.wall[1].Write(right)
	var slaps [2][slab]float32
	pace := smoothing(3200 + 4000*tiles)
	// the second one runs the room to and fro once more
	for i, level := range [2]float32{0.031 * knobs[1], 0.032 * knobs[2]} {
		way, last := float32(1+i), r.levels[i]
		for side := range slaps {
			var slap [slab]float32
			apart := 1 + 0.07*float32((side+i)&1)
			r.wall[side].Read(slap[:count], way*apart*r.at, way*apart*to)
			for j, v := range slap[:count] {
				slaps[side][j] += (last + (level-last)*float32(j)/float32(count)) * v
			}
		}
		r.levels[i] = level
	}
	r.at = to
	r.near.play(slaps[0][:count], slaps[1][:count], 0.45, 1)
	for side := range slaps {
		dull := r.dull[side]
		for j, v := range slaps[side][:count] {
			dull += pace * (v - dull)
			slaps[side][j] = dull
		}
		r.dull[side] = dull
	}
	// between two bare walls the slap goes on as a flutter
	for side := range slaps {
		var flutter [slab]float32
		r.tiles[side].Tap(flutter[:count], slapRoomTiles[side]-count, 0.4+0.5*tiles)
		r.bright[side].LowPass(flutter[:count])
		r.thin[side].HighPass(flutter[:count])
		for i, v := range flutter[:count] {
			flutter[i] = v + slaps[side][i]
			slaps[side][i] += 1.2 * tiles * v
		}
		r.tiles[side].Write(flutter[:count])
	}
	// the room hears the guitar and the wall
	for i := range left {
		left[i] = 0.5*left[i] + 0.35*slaps[0][i]
		right[i] = 0.5*right[i] + 0.35*slaps[1][i]
	}
	r.first.play(left, right, 0.65, knobs[4])
	r.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 0.8, damp: 1500 + 13000*tiles*tiles, depth: 0.0002 * Rate, rate: 0.6, blur: 0.6})
	level := 0.8 + 2.4*tiles
	ramp(left, right, r.levels[2], level)
	r.levels[2] = level
	for i := range left {
		left[i] += slaps[0][i]
		right[i] += slaps[1][i]
	}
}
