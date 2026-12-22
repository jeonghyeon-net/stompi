//go:build tamago

package debug

// Write keeps the end of the log.
func (d *Debug) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.log)+len(b) > cap(d.log) { // half of it goes
		d.log = append(make([]byte, 0, 32<<10), d.log[max(0, len(d.log)-16<<10):]...)
	}
	d.log = append(d.log, b...)
	return len(b), nil
}
