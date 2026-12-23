package midi

import (
	"slices"
	"testing"
)

func TestParser(t *testing.T) {
	for _, test := range []struct {
		name string
		in   []byte
		want []Message
	}{
		{"note on", []byte{0x90, 60, 100}, []Message{{0x90, [2]byte{60, 100}}}},
		{"note off", []byte{0x80, 60, 0}, []Message{{0x80, [2]byte{60, 0}}}},
		{"pitch bend", []byte{0xe0, 1, 64}, []Message{{0xe0, [2]byte{1, 64}}}},
		{"channel pressure", []byte{0xdf, 9}, []Message{{0xdf, [2]byte{9}}}},
		{"song position", []byte{0xf2, 1, 2}, []Message{{0xf2, [2]byte{1, 2}}}},
		{"running status", []byte{0xb0, 64, 127, 64, 0}, []Message{{0xb0, [2]byte{64, 127}}, {0xb0, [2]byte{64, 0}}}},
		{"program change", []byte{0xc3, 5, 6}, []Message{{0xc3, [2]byte{5}}, {0xc3, [2]byte{6}}}},
		{"real time inside", []byte{0x90, 60, 0xf8, 100}, []Message{{0xf8, [2]byte{}}, {0x90, [2]byte{60, 100}}}},
		{"system exclusive", []byte{0xf0, 0x7e, 1, 2, 0xf7, 0xc0, 1}, []Message{{0xc0, [2]byte{1}}}},
		{"system common ends running status", []byte{0x90, 60, 100, 0xf3, 2, 61, 100}, []Message{{0x90, [2]byte{60, 100}}, {0xf3, [2]byte{2}}}},
		{"tune request ends running status", []byte{0x90, 60, 100, 0xf6, 61, 100}, []Message{{0x90, [2]byte{60, 100}}, {0xf6, [2]byte{}}}},
		{"tune request", []byte{0xf6}, []Message{{0xf6, [2]byte{}}}},
		{"data before any status", []byte{1, 2, 0xc0, 3}, []Message{{0xc0, [2]byte{3}}}},
		{"a status cuts a message short", []byte{0x90, 60, 0xc0, 3}, []Message{{0xc0, [2]byte{3}}}},
	} {
		var parser Parser
		var got []Message
		for _, b := range test.in {
			if message, ok := parser.Feed(b); ok {
				got = append(got, message)
			}
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}
