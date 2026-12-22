//go:build !tamago

package effect

import "runtime"

func reserveCore() {}
func releaseCore() {}
func nap()         { runtime.Gosched() }
func wakeCores()   {}
