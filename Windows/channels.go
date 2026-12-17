package main

import (
	"encoding/binary"
	"math"
)

var modeNames = []string{"立体声", "单声道", "左右互换", "仅取左声道", "仅取右声道"}
var modes = map[string]int{}

func channels(data []byte, mode int) {
	if mode == 0 {
		return
	}
	for len(data) >= 8 {
		l, r := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])
		switch mode {
		case 1:
			l = math.Float32bits((math.Float32frombits(l) + math.Float32frombits(r)) * 0.5)
			r = l
		case 2:
			l, r = r, l
		case 3:
			r = l
		case 4:
			l = r
		}
		binary.LittleEndian.PutUint32(data, l)
		binary.LittleEndian.PutUint32(data[4:], r)
		data = data[8:]
	}
}
