package signal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

var errBroken = errors.New("this WAV file is broken")

// ReadWAV returns the channels of a WAV file, from -1 to 1, and its rate: PCM of
// 8, 16, 24 or 32 bits, or floating point of 32 or 64, plain or in
// WAVE_FORMAT_EXTENSIBLE. Of more channels than two it takes the first two, but
// all of four. It reads no more than most seconds, or
// as many numbers as that is at 192 kHz. Files are often not what
// their headers say, so it takes what there is.
func ReadWAV(data []byte, most int) ([][]float32, int, error) {
	if len(data) < 12 || string(data[8:12]) != "WAVE" || !slices.Contains([]string{"RIFF", "RF64", "BW64"}, string(data[:4])) {
		return nil, 0, errors.New("this is not a WAV file")
	}
	u16 := func(rest []byte) int { return int(binary.LittleEndian.Uint16(rest)) }
	var format, channels, rate, frame, bits int
	var samples []byte
	for bytes := data[12:]; len(bytes) >= 8; {
		id, size := string(bytes[:4]), int(binary.LittleEndian.Uint32(bytes[4:]))
		bytes = bytes[8:]
		if id == "data" && size == 0 {
			size = len(bytes) // it was written without going back to fill it in
		}
		chunk := bytes[:min(size, len(bytes))]
		switch {
		case id == "fmt " && len(chunk) >= 16:
			format, channels, bits = u16(chunk), u16(chunk[2:]), u16(chunk[14:])
			rate, frame = int(binary.LittleEndian.Uint32(chunk[4:])), u16(chunk[12:])
			if format == 0xfffe && len(chunk) >= 26 {
				format = u16(chunk[24:]) // the start of the GUID of the format within
			}
		case id == "data" && samples == nil:
			samples = chunk
		}
		bytes = bytes[len(chunk):]
		if size%2 == 1 && len(bytes) > 0 && bytes[0] == 0 { // some leave out the byte that makes it even
			bytes = bytes[1:]
		}
	}
	bits = (bits + 7) &^ 7
	if format == 1 && bits == 24 && frame == 4*channels { // in the upper part of 32
		bits = 32
	}
	var read func([]byte) float32
	switch {
	case format == 1 && bits == 8:
		read = func(bytes []byte) float32 { return (float32(bytes[0]) - 128) / (1 << 7) }
	case format == 1 && bits == 16:
		read = func(bytes []byte) float32 { return float32(int16(binary.LittleEndian.Uint16(bytes))) / (1 << 15) }
	case format == 1 && bits == 24:
		read = func(bytes []byte) float32 {
			return float32(int32(uint32(bytes[0])<<8|uint32(bytes[1])<<16|uint32(bytes[2])<<24)) / (1 << 31)
		}
	case format == 1 && bits == 32:
		read = func(bytes []byte) float32 { return float32(int32(binary.LittleEndian.Uint32(bytes))) / (1 << 31) }
	case format == 3 && bits == 32:
		read = func(bytes []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(bytes)) }
	case format == 3 && bits == 64:
		read = func(bytes []byte) float32 { return float32(math.Float64frombits(binary.LittleEndian.Uint64(bytes))) }
	case format == 0:
		return nil, 0, errBroken
	default:
		return nil, 0, fmt.Errorf("the pedal cannot play this kind of WAV file (format %d, %d bits)", format, bits)
	}
	if channels < 1 || rate < 8000 || rate > 768000 || samples == nil {
		return nil, 0, errBroken
	}
	frame = channels * bits / 8
	all := make([][]float32, min(channels, 2))
	if channels == 4 {
		all = make([][]float32, 4)
	}
	for c := range all {
		channel, at := gentle.Make[float32](min(len(samples)/frame, most*min(rate, 192000))), c*bits/8
		for part := range gentle.Pieces(channel) {
			for i := range part {
				v := read(samples[at:])
				if v != v || v > math.MaxFloat32 || v < -math.MaxFloat32 {
					return nil, 0, errBroken
				}
				part[i] = v
				at += frame
			}
		}
		all[c] = channel
	}
	return all, rate, nil
}
