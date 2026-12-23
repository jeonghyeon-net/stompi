//go:build tamago

package clock

import (
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/network"
)

func init() { set = board.SetTime }

// Set asks the internet for the time as soon as the network is there, until it answers.
func Set(link *network.Interface) {
	for pause := time.Second; ; time.Sleep(pause) {
		if link.Wait(time.Hour) != nil {
			continue
		}
		err := network.SetClock("pool.ntp.org")
		if err == nil {
			return
		}
		log.Print(err)
		pause = min(2*pause, time.Minute)
	}
}
