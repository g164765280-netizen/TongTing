package main

import (
	"bytes"
	"testing"
)

func TestCopyAndSilence(t *testing.T) {
	q, r := newFIFO(48000, 8), newFIFO(48000, 8)
	p := bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 480)
	q.add(p, 480, 0)
	r.add(p, 480, 0)
	q.consume(200)
	clear(p)
	if r.frames() != 480 || q.frames() != 280 || r.data[0] != 1 || q.data[7] != 8 {
		t.Fatal("copies not independent")
	}
	q.consume(280)
	q.add(nil, 480, 0)
	if !bytes.Equal(q.data, p) {
		t.Fatal("stale audio during silence")
	}
}
func TestDrift(t *testing.T) {
	for _, sign := range []int{-1, 1} {
		q := newFIFO(48000, 8)
		depth := 1200
		for i := 0; i < 60000; i++ {
			q.add(nil, 480, depth)
			depth += q.frames() - 480
			q.consume(q.frames())
			if i%10 == 0 {
				depth += sign
			}
			if depth < 500 || depth > 2100 {
				t.Fatal("clock drift", depth)
			}
		}
	}
}
func TestBackpressure(t *testing.T) {
	q := newFIFO(44100, 6)
	for i := 0; i < 40; i++ {
		q.add(nil, 441, 1000)
	}
	if q.frames() > 44100/8 || len(q.data)%6 != 0 {
		t.Fatal("invalid queue")
	}
	q.add(nil, 50000, 0)
	if q.frames() > 44100/8 {
		t.Fatal("oversized packet")
	}
}
