package action

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gocv.io/x/gocv"
)

// CaptureService handles webcam capture and ring buffer management
type CaptureService struct {
	ringBuffer *RingBuffer
	webcam     *gocv.VideoCapture
	fps        int
	width      int
	height     int
	running    bool
	mu         sync.RWMutex
}

// NewCaptureService creates a new capture service
func NewCaptureService(fps int, bufferDuration time.Duration) (*CaptureService, error) {
	webcam, err := gocv.OpenVideoCapture(0) // 0 is the default webcam
	if err != nil {
		return nil, fmt.Errorf("failed to open webcam: %w", err)
	}

	// Get webcam properties
	width := int(webcam.Get(gocv.VideoCaptureFrameWidth))
	height := int(webcam.Get(gocv.VideoCaptureFrameHeight))

	if width == 0 || height == 0 {
		// Set default resolution if not detected
		width = 640
		height = 480
		webcam.Set(gocv.VideoCaptureFrameWidth, float64(width))
		webcam.Set(gocv.VideoCaptureFrameHeight, float64(height))
	}

	// Set FPS
	webcam.Set(gocv.VideoCaptureFPS, float64(fps))

	return &CaptureService{
		ringBuffer: NewRingBuffer(bufferDuration, fps),
		webcam:     webcam,
		fps:        fps,
		width:      width,
		height:     height,
		running:    false,
	}, nil
}

// Start begins capturing frames from the webcam
func (cs *CaptureService) Start(ctx context.Context) error {
	cs.mu.Lock()
	if cs.running {
		cs.mu.Unlock()
		return fmt.Errorf("capture service is already running")
	}
	cs.running = true
	cs.mu.Unlock()

	frameDuration := time.Second / time.Duration(cs.fps)
	ticker := time.NewTicker(frameDuration)
	defer ticker.Stop()

	img := gocv.NewMat()
	defer img.Close()

	log.Printf("Starting capture at %dx%d @ %d fps\n", cs.width, cs.height, cs.fps)

	for {
		select {
		case <-ctx.Done():
			cs.mu.Lock()
			cs.running = false
			cs.mu.Unlock()
			return ctx.Err()
		case <-ticker.C:
			if ok := cs.webcam.Read(&img); !ok {
				log.Println("Failed to read from webcam")
				continue
			}

			if img.Empty() {
				continue
			}

			// Clone the image to store in buffer (so we don't hold the camera buffer)
			cloned := img.Clone()

			// Encode to JPEG for storage efficiency
			buf, err := gocv.IMEncode(gocv.JPEGFileExt, cloned)
			cloned.Close()

			if err != nil {
				log.Printf("Failed to encode frame: %v\n", err)
				continue
			}

			// Copy bytes before closing buf (GetBytes() returns internal pointer)
			jpegBytes := make([]byte, len(buf.GetBytes()))
			copy(jpegBytes, buf.GetBytes())
			buf.Close()

			frame := Frame{
				Data:      jpegBytes,
				Timestamp: time.Now(),
				Width:     img.Cols(),
				Height:    img.Rows(),
			}

			cs.ringBuffer.Add(frame)
		}
	}
}

// Stop stops the capture service
func (cs *CaptureService) Stop() {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if cs.webcam != nil {
		cs.webcam.Close()
	}
	cs.running = false
}

// IsRunning returns whether the service is currently running
func (cs *CaptureService) IsRunning() bool {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.running
}

// GetBufferSize returns the current number of frames in the buffer
func (cs *CaptureService) GetBufferSize() int {
	return cs.ringBuffer.Size()
}

// ExportToFrames saves the current buffer as individual frame images
func (cs *CaptureService) ExportToFrames(outputDir string) error {
	frames := cs.ringBuffer.GetFrames()
	if len(frames) == 0 {
		return fmt.Errorf("no frames in buffer")
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	for i, frame := range frames {
		filename := filepath.Join(outputDir, fmt.Sprintf("frame_%04d_%d.jpg", i, frame.Timestamp.UnixMilli()))
		if err := os.WriteFile(filename, frame.Data, 0644); err != nil {
			return fmt.Errorf("failed to write frame %d: %w", i, err)
		}
	}

	log.Printf("Exported %d frames to %s\n", len(frames), outputDir)
	return nil
}

// ExportToVideo creates a video file from the buffered frames
func (cs *CaptureService) ExportToVideo(outputPath string) error {
	frames := cs.ringBuffer.GetFrames()
	if len(frames) == 0 {
		return fmt.Errorf("no frames in buffer")
	}

	// Create output directory if needed
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Use the first frame to get dimensions
	firstFrame := frames[0]

	// Create video writer
	writer, err := gocv.VideoWriterFile(
		outputPath,
		"avc1", // H.264 codec
		float64(cs.fps),
		firstFrame.Width,
		firstFrame.Height,
		true,
	)
	if err != nil {
		return fmt.Errorf("failed to create video writer: %w", err)
	}
	defer writer.Close()

	// Write each frame to the video
	for i, frame := range frames {
		// Decode JPEG bytes to Mat
		img, err := gocv.IMDecode(frame.Data, gocv.IMReadColor)
		if err != nil {
			log.Printf("Failed to decode frame %d: %v\n", i, err)
			continue
		}

		if img.Empty() {
			log.Printf("Frame %d is empty after decode\n", i)
			img.Close()
			continue
		}

		// Write the frame
		if err := writer.Write(img); err != nil {
			log.Printf("Failed to write frame %d: %v\n", i, err)
		}

		img.Close()
	}

	log.Printf("Exported %d frames to video: %s\n", len(frames), outputPath)
	return nil
}

// SaveSnapshot saves the most recent frame as an image
func (cs *CaptureService) SaveSnapshot(outputPath string) error {
	frames := cs.ringBuffer.GetFrames()
	if len(frames) == 0 {
		return fmt.Errorf("no frames in buffer")
	}

	// Get the most recent frame
	lastFrame := frames[len(frames)-1]

	// Create output directory if needed
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Write the JPEG data directly
	if err := os.WriteFile(outputPath, lastFrame.Data, 0644); err != nil {
		return fmt.Errorf("failed to write snapshot: %w", err)
	}

	log.Printf("Saved snapshot to: %s\n", outputPath)
	return nil
}

// GetStats returns statistics about the capture service
func (cs *CaptureService) GetStats() map[string]interface{} {
	frames := cs.ringBuffer.GetFrames()

	stats := map[string]interface{}{
		"running":       cs.IsRunning(),
		"frame_count":   len(frames),
		"fps":           cs.fps,
		"width":         cs.width,
		"height":        cs.height,
		"buffer_duration": cs.ringBuffer.duration.Seconds(),
	}

	if len(frames) > 0 {
		stats["oldest_frame"] = frames[0].Timestamp
		stats["newest_frame"] = frames[len(frames)-1].Timestamp
		stats["buffer_span_seconds"] = frames[len(frames)-1].Timestamp.Sub(frames[0].Timestamp).Seconds()
	}

	return stats
}
