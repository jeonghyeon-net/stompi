//go:build tamago

package main

import (
	"fmt"
	"runtime"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
)

func main() {
	fmt.Printf("Hello from stompi: %s, %d cores, %.1f °C\n",
		runtime.Version(), runtime.GOMAXPROCS(0), float64(board.Temperature())/1000)
	for on := true; ; on = !on {
		board.ACTLED(on)
		time.Sleep(500 * time.Millisecond)
	}
}
