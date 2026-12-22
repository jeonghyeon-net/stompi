package midi

// Parser finds the messages in a stream. A channel message may leave out its
// status byte when it is the same as the one before (running status). Real
// time messages, 0xf8 and up, may come between any two bytes. System
// Exclusive messages are skipped.
type Parser struct {
	status    byte // of the message being read, 0 for none
	data      [2]byte
	count     int  // data bytes read
	exclusive bool // in a System Exclusive message
}

// Feed takes the next byte and returns a message when it ends one.
func (p *Parser) Feed(next byte) (Message, bool) {
	switch {
	case next >= 0xf8:
		return Message{Status: next}, true
	case next == 0xf0:
		p.status, p.exclusive = 0, true
		return Message{}, false
	case next >= 0x80:
		p.exclusive, p.count = false, 0
		p.status = next
		if next >= 0xf0 { // system common, which ends running status
			p.status = 0
			if Length(next) > 0 {
				p.status = next
			} else if next != 0xf7 {
				return Message{Status: next}, true
			}
		}
		return Message{}, false
	case p.exclusive || p.status == 0:
		return Message{}, false
	}
	p.data[p.count] = next
	if p.count++; p.count < Length(p.status) {
		return Message{}, false
	}
	message := Message{Status: p.status, Data: p.data}
	p.count, p.data = 0, [2]byte{}
	if p.status >= 0xf0 {
		p.status = 0
	}
	return message, true
}
