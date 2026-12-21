package midi

// Parser finds the messages in a stream. A channel message may leave out its
// status byte when it is the same as the one before (running status). Real
// time messages, 0xf8 and up, may come between any two bytes. System
// Exclusive messages are skipped.
type Parser struct {
	status byte // of the message being read, 0 for none
	data   [2]byte
	n      int  // data bytes read
	sysex  bool // in a System Exclusive message
}

// Feed takes the next byte and returns a message when it ends one.
func (p *Parser) Feed(b byte) (Message, bool) {
	switch {
	case b >= 0xf8:
		return Message{Status: b}, true
	case b == 0xf0:
		p.status, p.sysex = 0, true
		return Message{}, false
	case b >= 0x80:
		p.sysex, p.n = false, 0
		p.status = b
		if b >= 0xf0 { // system common, which ends running status
			p.status = 0
			if Length(b) > 0 {
				p.status = b
			} else if b != 0xf7 {
				return Message{Status: b}, true
			}
		}
		return Message{}, false
	case p.sysex || p.status == 0:
		return Message{}, false
	}
	p.data[p.n] = b
	if p.n++; p.n < Length(p.status) {
		return Message{}, false
	}
	m := Message{Status: p.status, Data: p.data}
	p.n, p.data = 0, [2]byte{}
	if p.status >= 0xf0 {
		p.status = 0
	}
	return m, true
}
