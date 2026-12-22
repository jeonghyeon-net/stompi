// Package midi reads MIDI 1.0 messages out of a stream of bytes.
package midi

// Message is a channel message, or a system message other than System
// Exclusive. Data holds as many bytes as Length says.
type Message struct {
	Status byte
	Data   [2]byte
}

// Channel is 0 to 15, for the channel messages.
func (m Message) Channel() int { return int(m.Status & 0x0f) }

// Pressed reports whether a foot switch went down: a Program Change, a Note On
// or a Control Change to 64 or more. A Note On with velocity 0 is a Note Off.
func (m Message) Pressed() bool {
	switch m.Status & 0xf0 {
	case 0xc0:
		return true
	case 0x90:
		return m.Data[1] > 0
	case 0xb0:
		return m.Data[1] >= 64
	}
	return false
}

// Length returns the number of data bytes after a status byte.
func Length(status byte) int {
	switch {
	case status < 0x80:
		return 0
	case status < 0xc0, status >= 0xe0 && status < 0xf0, status == 0xf2:
		return 2
	case status < 0xe0, status == 0xf1, status == 0xf3:
		return 1
	}
	return 0
}
