package action

import (
	"sync"
	"time"
)

// Frame represents a single video frame with metadata
type Frame struct {
	Data      []byte
	Timestamp time.Time
	Width     int
	Height    int
}

// RingBuffer maintains a fixed-duration buffer of video frames
type RingBuffer struct {
	frames   []Frame
	capacity int
	head     int
	tail     int
	size     int
	duration time.Duration
	mu       sync.RWMutex
}

// NewRingBuffer creates a new ring buffer with the specified duration
func NewRingBuffer(duration time.Duration, fps int) *RingBuffer {
	capacity := int(duration.Seconds() * float64(fps))
	return &RingBuffer{
		frames:   make([]Frame, capacity),
		capacity: capacity,
		duration: duration,
	}
}

// Add inserts a new frame into the ring buffer
func (rb *RingBuffer) Add(frame Frame) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.frames[rb.head] = frame
	rb.head = (rb.head + 1) % rb.capacity

	if rb.size < rb.capacity {
		rb.size++
	} else {
		rb.tail = (rb.tail + 1) % rb.capacity
	}

	// Clean up old frames based on duration
	rb.cleanOldFrames()
}

// cleanOldFrames removes frames to maintain the buffer duration
// It keeps frames within the duration window relative to the most recent frame
func (rb *RingBuffer) cleanOldFrames() {
	if rb.size == 0 {
		return
	}

	// Get the most recent frame's timestamp (the one we just added)
	mostRecentIdx := (rb.head - 1 + rb.capacity) % rb.capacity
	mostRecentTime := rb.frames[mostRecentIdx].Timestamp

	// Calculate cutoff time relative to the most recent frame
	cutoffTime := mostRecentTime.Add(-rb.duration)

	// Remove frames older than the cutoff
	for rb.size > 0 {
		oldestFrame := rb.frames[rb.tail]
		if oldestFrame.Timestamp.Before(cutoffTime) {
			rb.tail = (rb.tail + 1) % rb.capacity
			rb.size--
		} else {
			break
		}
	}
}

// GetFrames returns all frames in the buffer in chronological order
func (rb *RingBuffer) GetFrames() []Frame {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	if rb.size == 0 {
		return []Frame{}
	}

	frames := make([]Frame, rb.size)
	for i := 0; i < rb.size; i++ {
		idx := (rb.tail + i) % rb.capacity
		frames[i] = rb.frames[idx]
	}

	return frames
}

// Size returns the current number of frames in the buffer
func (rb *RingBuffer) Size() int {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.size
}

// Clear removes all frames from the buffer
func (rb *RingBuffer) Clear() {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.head = 0
	rb.tail = 0
	rb.size = 0
}
