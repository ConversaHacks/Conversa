package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yourusername/conversa/action"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// Configuration
	fps := 30
	bufferDuration := 5 * time.Second

	// Create capture service
	service, err := action.NewCaptureService(fps, bufferDuration)
	if err != nil {
		log.Fatalf("Failed to create capture service: %v", err)
	}
	defer service.Stop()

	// Create context that listens for interrupt signals
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("\nReceived interrupt signal, shutting down...")
		cancel()
	}()

	// Start capture in a goroutine
	go func() {
		if err := service.Start(ctx); err != nil && err != context.Canceled {
			log.Printf("Capture service error: %v", err)
			cancel()
		}
	}()

	// Wait for service to start
	time.Sleep(500 * time.Millisecond)

	log.Println("Action service started. Press Ctrl+C to stop and export buffer.")
	log.Printf("Capturing at %d fps, maintaining %v buffer\n", fps, bufferDuration)

	// Periodically print stats
	statsTicker := time.NewTicker(2 * time.Second)
	defer statsTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Export the buffer before exiting
			log.Println("Exporting buffer...")

			timestamp := time.Now().Format("20060102_150405")

			// Export to video
			videoPath := fmt.Sprintf("output/recording_%s.mp4", timestamp)
			if err := service.ExportToVideo(videoPath); err != nil {
				log.Printf("Failed to export video: %v", err)
			} else {
				log.Printf("Video exported to: %s", videoPath)
			}

			// Also export individual frames
			framesDir := fmt.Sprintf("output/frames_%s", timestamp)
			if err := service.ExportToFrames(framesDir); err != nil {
				log.Printf("Failed to export frames: %v", err)
			} else {
				log.Printf("Frames exported to: %s", framesDir)
			}

			log.Println("Shutdown complete")
			return

		case <-statsTicker.C:
			stats := service.GetStats()
			log.Printf("Stats: %d frames, %.2fs span, running: %v",
				stats["frame_count"],
				stats["buffer_span_seconds"],
				stats["running"])
		}
	}
}
