package signal

// FlushDenormals makes this core treat numbers too small for a float32 as 0,
// since they slow the floating point unit down a hundred times, and gives
// every NaN the same bits. The audio loop calls it for every block, since a
// goroutine may change cores.
func FlushDenormals()
