package rig

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// waves makes a WAV file of noise that dies away, 16 bits.
func waves(rate, channels, frames int, seed uint32) []byte {
	data := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00")
	data = binary.LittleEndian.AppendUint16(data, uint16(channels))
	data = binary.LittleEndian.AppendUint32(data, uint32(rate))
	data = binary.LittleEndian.AppendUint32(data, uint32(2*rate*channels))
	data = binary.LittleEndian.AppendUint16(data, uint16(2*channels))
	data = append(data, "\x10\x00data\x00\x00\x00\x00"...)
	for i := range frames * channels {
		seed = seed*1664525 + 1013904223
		data = binary.LittleEndian.AppendUint16(data, uint16(int(int16(seed>>16))*(frames*channels-i/2)/(frames*channels)))
	}
	return data
}

// On a pedal of 1 GB nothing that somebody may do takes all the memory: the most
// that the program has had is less, with the garbage that waits for the limit.
func TestMemory(t *testing.T) {
	const alone = "STOMPI_ALONE" // in a process that has nothing of the other tests
	if os.Getenv(alone) == "" {
		command := exec.Command(os.Args[0], "-test.run=^TestMemory$", "-test.v")
		command.Env = append(os.Environ(), alone+"=1")
		output, err := command.CombinedOutput()
		if t.Logf("%s", output); err != nil {
			t.Error(err)
		}
		return
	}
	const pedal = 990 << 20
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(pedal / 4 * 3))
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	folder := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"impulses", "models"} {
		if err := os.Mkdir(filepath.Join(folder, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 4 {
		write("impulses/"+string(rune('a'+i))+".wav", waves(48000, 2, 30*48000, uint32(i)))
	}
	write("impulses/huge.wav", waves(192000, 4, biggest/8-100, 9))
	write("impulses/broken.wav", bytes.Repeat([]byte("RIFF    WAVEfmt "), biggest/16))
	write("models/broken.nam", bytes.Repeat([]byte(`{"weights":[`), biggest/12))
	write("models/huge.nam", append(append([]byte(`{"version":"0.5.4","architecture":"Linear","config":{"receptive_field":8,"bias":false},"weights":[`),
		bytes.Repeat([]byte("0.1234567,"), biggest/10-20)...), "0]}"...))

	background := context.Background()
	rig, _, _ := open(t, folder)
	add := func(kind, file string) int {
		for i := range most {
			chain := rig.chain
			if _, err := rig.Add(background, &proto.AddRequest{Kind: kind, File: file, Place: most}); err != nil {
				if rig.chain != chain || rig.state.Get().Full > 1 {
					t.Errorf("%s: after %v the chain is %v full", file, err, rig.state.Get().Full)
				}
				return i
			}
		}
		return most
	}
	empty := func() {
		for _, block := range rig.state.Get().Chain {
			if _, err := rig.Remove(background, &proto.BlockRequest{Id: block.Id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(what string, count, least, most int) {
		t.Helper()
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		t.Logf("%2d of %s, at most %d MB until now, %d collections", count, what, memory.HeapSys>>20, memory.NumGC)
		if count < least || count > most || memory.HeapSys > pedal {
			t.Errorf("%d of %s, %d MB", count, what, memory.HeapSys>>20)
		}
	}
	check("the same long response", add("impulse-response-reverb", "a.wav"), 5, 8)

	// a preset that is too much is refused before it takes any memory
	preset := &proto.Preset{Name: "Too much"}
	for i := range most {
		preset.Chain = append(preset.Chain, &proto.Block{Id: uint32(i + 1), Kind: "impulse-response-reverb", On: true, File: string(rune('a'+i%4)) + ".wav"})
	}
	rig.presets[1] = preset
	if err := rig.load(1); err == nil {
		t.Error("a preset with so many long responses is not refused")
	}
	check("nothing", 0, 0, 0)
	empty()
	for i, file := range []string{"a.wav", "b.wav", "c.wav", "d.wav"} {
		if _, err := rig.Add(background, &proto.AddRequest{Kind: "impulse-response-reverb", File: file}); (err != nil) != (i > 2) {
			t.Errorf("different response %d: %v", i+1, err)
		}
	}
	empty()
	check("loopers", add("looper", ""), 6, most)
	empty()
	check("the biggest file", add("impulse-response-reverb", "huge.wav"), 1, 4)
	empty()
	for kind, file := range map[string]string{"impulse-response": "broken.wav", "neural-amp-modeler": "broken.nam"} {
		if _, err := rig.Add(background, &proto.AddRequest{Kind: kind, File: file}); err != nil {
			t.Errorf("%s: %v", file, err) // it passes the sound through
		}
		check(file, 1, 1, 1)
		empty()
	}
	if _, err := rig.Add(background, &proto.AddRequest{Kind: "neural-amp-modeler", File: "huge.nam"}); err != nil {
		t.Error(err)
	}
	check("the biggest model", 1, 1, 1)
}
