//go:build tamago

package effect

import (
	"runtime"

	"github.com/jeonghyeon-net/go-raspi5/board"
)

func reserveCore() { board.Reserve() }
func releaseCore() { board.Release() }
func wakeCores()   { board.Wake() }

// nap waits until another core calls wakeCores, or a moment.
func nap() {
	if !board.Nap() {
		runtime.Gosched()
	}
}
