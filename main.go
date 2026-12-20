//go:build tamago

// Stompi is a guitar multi-effects pedal on a Raspberry Pi 5.
package main

import (
	"fmt"
	"runtime"

	"github.com/jeonghyeon-net/go-raspi5/board"
)

func main() {
	fmt.Printf("Hello from stompi: %s, %d cores, %.1f °C\n",
		runtime.Version(), runtime.GOMAXPROCS(0), float64(board.Temperature())/1000)
}
