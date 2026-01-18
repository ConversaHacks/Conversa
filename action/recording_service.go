package action

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"gocv.io/x/gocv"
)

// RecordingService manages a 15-second buffer and records on command
type RecordingService struct {
	ringBuffer    *RingBuffer
	webcam        *gocv.VideoCapture
	fps           int
	width         int
	height        int
	running       bool
	recording     bool
	commandChan   chan Command
	recordingData []Frame
	mu            sync.RWMutex
}

// NewRecordingService creates a new recording service
func NewRecordingService(fps int, commandChan chan Command) (*RecordingService, error) {
	webcam, err := gocv.OpenVideoCapture(0)
	if err != nil {
		return nil, fmt.Errorf("failed to open webcam: %w", err)
	}

	width := int(webcam.Get(gocv.VideoCaptureFrameWidth))
	height := int(webcam.Get(gocv.VideoCaptureFrameHeight))

	if width == 0 || height == 0 {
		width = 640
		height = 480
		webcam.Set(gocv.VideoCaptureFrameWidth, float64(width))
		webcam.Set(gocv.VideoCaptureFrameHeight, float64(height))
	}

	webcam.Set(gocv.VideoCaptureFPS, float64(fps))

	bufferDuration := 15 * time.Second

	return &RecordingService{
		ringBuffer:    NewRingBuffer(bufferDuration, fps),
		webcam:        webcam,
		fps:           fps,
		width:         width,
		height:        height,
		commandChan:   commandChan,
		recordingData: make([]Frame, 0),
	}, nil
}

// Start begins the recording service
func (rs *RecordingService) Start(ctx context.Context) error {
	rs.mu.Lock()
	if rs.running {
		rs.mu.Unlock()
		return fmt.Errorf("recording service is already running")
	}
	rs.running = true
	rs.mu.Unlock()

	frameDuration := time.Second / time.Duration(rs.fps)
	ticker := time.NewTicker(frameDuration)
	defer ticker.Stop()

	img := gocv.NewMat()
	defer img.Close()

	log.Printf("RecordingService: Started with 15s buffer at %dx%d @ %d fps\n", rs.width, rs.height, rs.fps)

	for {
		select {
		case <-ctx.Done():
			rs.mu.Lock()
			rs.running = false
			rs.mu.Unlock()
			return ctx.Err()

		case cmd := <-rs.commandChan:
			rs.handleCommand(cmd)

		case <-ticker.C:
			if ok := rs.webcam.Read(&img); !ok {
				log.Println("RecordingService: Failed to read from webcam")
				continue
			}

			if img.Empty() {
				continue
			}

			cloned := img.Clone()
			buf, err := gocv.IMEncode(gocv.JPEGFileExt, cloned)
			cloned.Close()

			if err != nil {
				log.Printf("RecordingService: Failed to encode frame: %v\n", err)
				continue
			}

			jpegBytes := make([]byte, len(buf.GetBytes()))
			copy(jpegBytes, buf.GetBytes())
			buf.Close()

			frame := Frame{
				Data:      jpegBytes,
				Timestamp: time.Now(),
				Width:     img.Cols(),
				Height:    img.Rows(),
			}

			// Always add to ring buffer
			rs.ringBuffer.Add(frame)

			// If recording, also add to recording data
			rs.mu.Lock()
			if rs.recording {
				rs.recordingData = append(rs.recordingData, frame)
			}
			rs.mu.Unlock()
		}
	}
}

// handleCommand processes commands from the action service
func (rs *RecordingService) handleCommand(cmd Command) {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	switch cmd.Type {
	case CommandStartRecording:
		if !rs.recording {
			log.Println("RecordingService: START command received")
			rs.recording = true
			// Include the 15-second buffer before the start command
			bufferFrames := rs.ringBuffer.GetFrames()
			rs.recordingData = make([]Frame, len(bufferFrames))
			copy(rs.recordingData, bufferFrames)
			log.Printf("RecordingService: Started recording (included %d buffered frames)\n", len(bufferFrames))
		}

	case CommandStopRecording:
		if rs.recording {
			log.Println("RecordingService: STOP command received")
			rs.recording = false
			log.Printf("RecordingService: Stopped recording (%d total frames, %.2fs)\n",
				len(rs.recordingData),
				rs.calculateDuration(rs.recordingData))
		}
	}
}

// calculateDuration calculates the duration of a set of frames
func (rs *RecordingService) calculateDuration(frames []Frame) float64 {
	if len(frames) < 2 {
		return 0
	}
	return frames[len(frames)-1].Timestamp.Sub(frames[0].Timestamp).Seconds()
}

// ExportRecording exports the recorded data to files
func (rs *RecordingService) ExportRecording(outputPath string) error {
	rs.mu.RLock()
	frames := make([]Frame, len(rs.recordingData))
	copy(frames, rs.recordingData)
	rs.mu.RUnlock()

	if len(frames) == 0 {
		return fmt.Errorf("no recording data to export")
	}

	// Create video writer
	writer, err := gocv.VideoWriterFile(
		outputPath,
		"avc1",
		float64(rs.fps),
		frames[0].Width,
		frames[0].Height,
		true,
	)
	if err != nil {
		return fmt.Errorf("failed to create video writer: %w", err)
	}
	defer writer.Close()

	// Write each frame
	for i, frame := range frames {
		img, err := gocv.IMDecode(frame.Data, gocv.IMReadColor)
		if err != nil {
			log.Printf("RecordingService: Failed to decode frame %d: %v\n", i, err)
			continue
		}

		if img.Empty() {
			img.Close()
			continue
		}

		if err := writer.Write(img); err != nil {
			log.Printf("RecordingService: Failed to write frame %d: %v\n", i, err)
		}

		img.Close()
	}

	duration := rs.calculateDuration(frames)
	log.Printf("RecordingService: Exported %d frames (%.2fs) to: %s\n", len(frames), duration, outputPath)
	return nil
}

// ClearRecording clears the recorded data
func (rs *RecordingService) ClearRecording() {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.recordingData = make([]Frame, 0)
	log.Println("RecordingService: Recording data cleared")
}

// IsRecording returns whether currently recording
func (rs *RecordingService) IsRecording() bool {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	return rs.recording
}

// GetStats returns statistics about the recording service
func (rs *RecordingService) GetStats() map[string]interface{} {
	rs.mu.RLock()
	defer rs.mu.RUnlock()

	bufferFrames := rs.ringBuffer.GetFrames()

	stats := map[string]interface{}{
		"running":              rs.running,
		"recording":            rs.recording,
		"buffer_frame_count":   len(bufferFrames),
		"recording_frame_count": len(rs.recordingData),
		"fps":                  rs.fps,
		"width":                rs.width,
		"height":               rs.height,
	}

	if len(bufferFrames) > 0 {
		stats["buffer_span_seconds"] = bufferFrames[len(bufferFrames)-1].Timestamp.Sub(bufferFrames[0].Timestamp).Seconds()
	}

	if len(rs.recordingData) > 0 {
		stats["recording_duration_seconds"] = rs.calculateDuration(rs.recordingData)
	}

	return stats
}

// Stop stops the recording service
func (rs *RecordingService) Stop() {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	if rs.webcam != nil {
		rs.webcam.Close()
	}
	rs.running = false
	rs.recording = false
}
