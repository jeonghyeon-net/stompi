package effect

func init() {
	for name, knobs := range map[string][]string{"flip-top": {"gain"}, "clear-bass": {"growl"}, "slap": {"gain"},
		"studio-channel": {"gain", "iron"}, "parallel-bass": {"distortion", "gain"}} {
		gains[name] = knobs
	}
	setup("clear-bass", "frequency", map[string]float32{"middle": 100})
}
