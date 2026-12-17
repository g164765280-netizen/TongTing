package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestStereoModes(t *testing.T) {
	for mode, pair := range [][2]float32{{0.5, -0.25}, {0.125, 0.125}, {-0.25, 0.5}, {0.5, 0.5}, {-0.25, -0.25}} {
		data := make([]byte, 800)
		for i := 0; i < 100; i++ {
			binary.LittleEndian.PutUint32(data[i*8:], math.Float32bits(0.5))
			binary.LittleEndian.PutUint32(data[i*8+4:], math.Float32bits(-0.25))
		}
		channels(data, mode)
		for i := 0; i < 200; i++ {
			if math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:])) != pair[i%2] {
				t.Fatal(mode, i)
			}
		}
	}
}
