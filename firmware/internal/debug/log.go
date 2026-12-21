//go:build tamago

package debug

// Write keeps the end of the log.
func (d *Debug) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.log = append(d.log, b...)
	d.log = d.log[max(0, len(d.log)-16<<10):]
	return len(b), nil
}
