package effect

// Notes are the lengths that a time or a rate may follow the tempo in, as a
// switch: "free" leaves the knob of the time in charge.
var Notes = []string{"free", "1/1", "1/2", "1/2.", "1/2t", "1/4", "1/4.", "1/4t", "1/8", "1/8.", "1/8t", "1/16", "1/16.", "1/16t", "5/16"}

// beats are their lengths in beats, quarter notes.
var beats = []float32{0, 4, 2, 3, 4.0 / 3, 1, 1.5, 2.0 / 3, 0.5, 0.75, 1.0 / 3, 0.25, 0.375, 1.0 / 6, 1.25}

// Seconds returns how long a note of Notes is at the tempo, or 0 for free.
func Seconds(note float32, context *Context) float32 {
	i := int(note + 0.5)
	if i <= 0 || i >= len(beats) || context.Tempo <= 0 {
		return 0
	}
	return beats[i] * 60 / context.Tempo
}
