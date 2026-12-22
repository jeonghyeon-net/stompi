package dsp

import (
	"encoding/binary"
	"errors"
	"math"
)

// ReadWAV returns the first two channels of a WAV file, from -1 to 1, and its
// rate: PCM of 8, 16, 24 or 32 bits, or floating point of 32 or 64, plain or
// in WAVE_FORMAT_EXTENSIBLE. It reads no more than most seconds.
func ReadWAV(data []byte, most int) ([][]float32, int, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, errors.New("not a WAV file")
	}
	u16 := func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) }
	var format, channels, rate, bits int
	var samples []byte
	for b := data[12:]; len(b) >= 8; {
		id, size := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:]))
		b = b[8:]
		chunk := b[:min(size, len(b))]
		switch {
		case id == "fmt " && len(chunk) >= 16:
			format, channels, bits = u16(chunk), u16(chunk[2:]), u16(chunk[14:])
			rate = int(binary.LittleEndian.Uint32(chunk[4:]))
			if format == 0xfffe && len(chunk) >= 26 {
				format = u16(chunk[24:]) // the start of the GUID of the format within
			}
		case id == "data" && samples == nil:
			samples = chunk
		}
		b = b[min(len(b), size+size&1):]
	}
	var read func([]byte) float32
	switch {
	case format == 1 && bits == 8:
		read = func(b []byte) float32 { return (float32(b[0]) - 128) / (1 << 7) }
	case format == 1 && bits == 16:
		read = func(b []byte) float32 { return float32(int16(binary.LittleEndian.Uint16(b))) / (1 << 15) }
	case format == 1 && bits == 24:
		read = func(b []byte) float32 {
			return float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)) / (1 << 31)
		}
	case format == 1 && bits == 32:
		read = func(b []byte) float32 { return float32(int32(binary.LittleEndian.Uint32(b))) / (1 << 31) }
	case format == 3 && bits == 32:
		read = func(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
	case format == 3 && bits == 64:
		read = func(b []byte) float32 { return float32(math.Float64frombits(binary.LittleEndian.Uint64(b))) }
	default:
		return nil, 0, errors.New("a kind of WAV file that cannot be read")
	}
	if channels < 1 || rate < 8000 || rate > 768000 || samples == nil {
		return nil, 0, errors.New("a broken WAV file")
	}
	frame := channels * bits / 8
	all := make([][]float32, min(channels, 2))
	for c := range all {
		x := make([]float32, min(len(samples)/frame, most*rate))
		for i := range x {
			v := read(samples[i*frame+c*bits/8:])
			if v != v || v > math.MaxFloat32 || v < -math.MaxFloat32 {
				return nil, 0, errors.New("a WAV file with numbers that are not")
			}
			x[i] = v
		}
		all[c] = x
	}
	return all, rate, nil
}
