package main

// Each playback client runs on its own clock. Keep a small independent
// backlog and nudge it by one whole frame per packet outside the guard band.
type fifo struct {
	data        []byte
	width, rate int
}

func newFIFO(rate, width int) *fifo {
	return &fifo{data: make([]byte, 0, rate*width/8/width*width), width: width, rate: rate}
}
func (q *fifo) frames() int { return len(q.data) / q.width }
func (q *fifo) consume(n int) {
	k := n * q.width
	q.data = q.data[:copy(q.data, q.data[k:])]
}
func (q *fifo) add(packet []byte, frames, padding int) {
	if frames == 0 {
		return
	}
	w := q.width
	limit := cap(q.data) / w
	if frames >= limit {
		if packet != nil {
			packet = packet[(frames-limit)*w:]
		}
		frames = limit
		q.data = q.data[:0]
	}
	if q.frames()+frames > limit {
		q.consume(q.frames() + frames - limit)
	}
	depth := q.frames() + padding
	start := len(q.data)
	q.data = q.data[:start+frames*w]
	if packet == nil {
		clear(q.data[start:])
	} else {
		copy(q.data[start:], packet[:frames*w])
	}
	if depth > q.rate*42/1000 && frames > 1 {
		q.data = q.data[:len(q.data)-w]
	} else if depth > 0 && depth < q.rate*12/1000 && q.frames() < limit {
		q.data = append(q.data, q.data[len(q.data)-w:]...)
	}
}
