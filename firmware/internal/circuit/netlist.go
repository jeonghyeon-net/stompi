package circuit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// A part is a line of a netlist. Its nodes are numbers, and ground is -1.
type part struct {
	kind   byte
	name   string
	nodes  []int
	values []float64
	knob   int       // that turns it, or -1
	moves  bool      // a resistor that Process moves
	places []float64 // of a switch
}

// A netlist is a circuit as text, one part a line. Volts, ohms, farads and henries, with p n u m k M:
//
//	IN node                                the guitar
//	OUT node [node]
//	R1 a b 10k [moves]                     moves: Process gets its conductance
//	C1 a b 47n
//	R2 a b 10k|47k|1000M voice             a switch, for R and C: a knob that takes one of these values
//	L1 a b 2.6
//	K1 L1 L2 0.99                          couples two coils to a transformer
//	V1 plus minus 9
//	I1 from to 1m
//	W1 a wiper b 100k 0.5 [middle]         a pot; the wiper is at a for 1. A name in place of the 0.5 makes it a knob.
//	                                       middle: what lies between b and the wiper at half a turn, 0.5 or 0.15 for audio
//	O1 out plus minus low high gain [bandwidth slew]   an amplifier with its rails, hertz (3M) and volts a microsecond
//	D1 anode cathode Is n
//	Q1 collector base emitter 1 flow forward backward [Early leak]    -1 for PNP
//	G1 collector base emitter 1 flow forward backward [and ten more]  see charge
//	J1 drain gate source 1 flow pinch [rise]                          -1 for a P channel, pinch is below 0 for both
//	M1 drain gate source 1 slope threshold [rise]
//	E1 plus minus plus minus gain          the volts between the last two, so many times, between the first two
//	T1 plate grid cathode mu power divide bend knee [ohms bend offset]     after Koren, then the grid that conducts
//	P1 plate screen grid cathode mu power divide divide bend knee [ohms bend offset]
type netlist struct {
	parts     []part
	nodes     int
	couplings []coupling
	out       [2]int
	knobs     []string
}

type coupling struct {
	first, second int // parts
	mutual        float64
}

const thermal = 8.617333e-5 * 300.15 // volts, of a junction at 27 degrees

var pins = map[byte]int{'N': 1, 'I': 2, 'R': 2, 'C': 2, 'L': 2, 'V': 2, 'W': 3, 'O': 3, 'D': 2, 'Q': 3, 'G': 3, 'J': 3, 'M': 3, 'E': 4, 'T': 3, 'P': 4}

var scales = map[byte]float64{'f': 1e-15, 'p': 1e-12, 'n': 1e-9, 'u': 1e-6, 'm': 1e-3, 'k': 1e3, 'M': 1e6}

func number(text string) (float64, bool) {
	scale := 1.0
	if text != "" {
		if s, ok := scales[text[len(text)-1]]; ok {
			scale, text = s, text[:len(text)-1]
		}
	}
	value, err := strconv.ParseFloat(text, 64)
	return value * scale, err == nil
}

func parse(text string) *netlist {
	n, nodes, places := &netlist{}, map[string]int{"0": -1}, map[string]int{}
	node := func(name string) int {
		if _, ok := nodes[name]; !ok {
			nodes[name] = len(nodes) - 1
		}
		return nodes[name]
	}
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		p := part{kind: words[0][0], name: words[0], knob: -1}
		switch p.kind {
		case 'I':
			if p.name == "IN" {
				p.kind = 'N'
			}
		case 'O':
			if p.name == "OUT" {
				n.out = [2]int{node(words[1]), -1}
				if len(words) > 2 {
					n.out[1] = node(words[2])
				}
				continue
			}
		case 'K':
			first, second := places[words[1]], places[words[2]]
			factor, _ := number(words[3])
			n.couplings = append(n.couplings, coupling{first, second, factor * math.Sqrt(n.parts[first].values[0]*n.parts[second].values[0])})
			continue
		}
		words = words[1:]
		for range pins[p.kind] {
			p.nodes = append(p.nodes, node(words[0]))
			words = words[1:]
		}
		for _, word := range words {
			value, ok := number(word)
			switch {
			case strings.Contains(word, "|"):
				for word := range strings.SplitSeq(word, "|") {
					value, ok := number(word)
					if !ok {
						panic(fmt.Sprintf("what is %s in %s?", word, line))
					}
					p.places = append(p.places, value)
				}
				value = p.places[0]
			case ok:
			case word == "moves":
				p.moves = true
				continue
			case p.kind == 'W' || p.places != nil:
				for p.knob = 0; p.knob < len(n.knobs) && n.knobs[p.knob] != word; p.knob++ {
				}
				if p.knob == len(n.knobs) {
					n.knobs = append(n.knobs, word)
				}
			default:
				panic(fmt.Sprintf("what is %s in %s?", word, line))
			}
			p.values = append(p.values, value)
		}
		places[p.name] = len(n.parts)
		n.parts = append(n.parts, p)
	}
	n.nodes = len(nodes) - 1
	return n
}

// value returns a value that a line may leave out.
func (p *part) value(at int, usual float64) float64 {
	if at < len(p.values) {
		return p.values[at]
	}
	return usual
}

// size is the first value, for a switch that of its place.
func (p *part) size(knobs []float64) float64 {
	if p.places == nil {
		return p.values[0]
	}
	return p.places[int(math.Round(min(max(knobs[p.knob], 0), 1)*float64(len(p.places)-1)))]
}

// fraction is how much of a pot lies between b and the wiper.
func (p *part) fraction(knobs []float64) float64 {
	turn, middle := p.values[1], p.value(2, 0.5)
	if p.knob >= 0 {
		turn = knobs[p.knob]
	}
	turn = min(max(turn, 0), 1)
	if middle == 0.5 {
		return turn
	}
	bend := 1/middle - 1
	bend *= bend
	return (math.Pow(bend, turn) - 1) / (bend - 1)
}
