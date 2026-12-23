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
