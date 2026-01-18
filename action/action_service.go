package action

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"gocv.io/x/gocv"
)

// ActionService monitors a 5-second buffer and detects conversations
type ActionService struct {
	ringBuffer        *RingBuffer
	webcam            *gocv.VideoCapture
	fps               int
	width             int
	height            int
	running           bool
	commandChan       chan Command
	analyzer          *ConversationAnalyzer
	isConversationActive bool
	mu                sync.RWMutex
}

// NewActionService creates a new action service
func NewActionService(fps int, commandChan chan Command, analyzer *ConversationAnalyzer) (*ActionService, error) {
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

	bufferDuration := 5 * time.Second

	return &ActionService{
		ringBuffer:  NewRingBuffer(bufferDuration, fps),
		webcam:      webcam,
		fps:         fps,
		width:       width,
		height:      height,
		commandChan: commandChan,
		analyzer:    analyzer,
	}, nil
}

// Start begins the action service
func (as *ActionService) Start(ctx context.Context) error {
	as.mu.Lock()
	if as.running {
		as.mu.Unlock()
		return fmt.Errorf("action service is already running")
	}
	as.running = true
	as.mu.Unlock()

	frameDuration := time.Second / time.Duration(as.fps)
	ticker := time.NewTicker(frameDuration)
	defer ticker.Stop()

	// Analyze buffer every 5 seconds
	analysisTicker := time.NewTicker(5 * time.Second)
	defer analysisTicker.Stop()

	img := gocv.NewMat()
	defer img.Close()

	log.Printf("ActionService: Started with 5s buffer at %dx%d @ %d fps\n", as.width, as.height, as.fps)

	for {
		select {
		case <-ctx.Done():
			as.mu.Lock()
			as.running = false
			as.mu.Unlock()
			return ctx.Err()

		case <-analysisTicker.C:
			as.analyzeBuffer()

		case <-ticker.C:
			if ok := as.webcam.Read(&img); !ok {
				log.Println("ActionService: Failed to read from webcam")
				continue
			}

			if img.Empty() {
				continue
			}

			cloned := img.Clone()
			buf, err := gocv.IMEncode(gocv.JPEGFileExt, cloned)
			cloned.Close()

			if err != nil {
				log.Printf("ActionService: Failed to encode frame: %v\n", err)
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

			as.ringBuffer.Add(frame)
		}
	}
}

// analyzeBuffer analyzes the current buffer for conversation
func (as *ActionService) analyzeBuffer() {
	frames := as.ringBuffer.GetFrames()
	if len(frames) == 0 {
		return
	}

	// Analyze the buffer
	result := as.analyzer.AnalyzeBuffer(frames)

	as.mu.Lock()
	wasActive := as.isConversationActive
	as.isConversationActive = result.IsConversation
	as.mu.Unlock()

	if result.IsConversation {
		log.Printf("ActionService: Conversation DETECTED (confidence: %.2f%%, reason: %s)\n",
			result.Confidence*100, result.Reason)

		// Send START command if conversation just started
		if !wasActive {
			cmd := NewCommand(CommandStartRecording)
			cmd.Metadata["confidence"] = result.Confidence
			cmd.Metadata["reason"] = result.Reason
			as.commandChan <- cmd
		}
	} else {
		log.Printf("ActionService: No conversation (confidence: %.2f%%, reason: %s)\n",
			result.Confidence*100, result.Reason)

		// Send STOP command if conversation just ended
		if wasActive {
			cmd := NewCommand(CommandStopRecording)
			cmd.Metadata["reason"] = result.Reason
			as.commandChan <- cmd
		}
	}
}

// GetStats returns statistics about the action service
func (as *ActionService) GetStats() map[string]interface{} {
	as.mu.RLock()
	defer as.mu.RUnlock()

	frames := as.ringBuffer.GetFrames()

	stats := map[string]interface{}{
		"running":                as.running,
		"conversation_active":    as.isConversationActive,
		"buffer_frame_count":     len(frames),
		"fps":                    as.fps,
		"width":                  as.width,
		"height":                 as.height,
	}

	if len(frames) > 0 {
		stats["buffer_span_seconds"] = frames[len(frames)-1].Timestamp.Sub(frames[0].Timestamp).Seconds()
	}

	return stats
}

// Stop stops the action service
func (as *ActionService) Stop() {
	as.mu.Lock()
	defer as.mu.Unlock()

	if as.webcam != nil {
		as.webcam.Close()
	}
	as.running = false
}
