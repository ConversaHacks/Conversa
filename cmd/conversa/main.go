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

	// Create command channel for service communication
	commandChan := make(chan action.Command, 10)

	// Create conversation analyzer (mock Gemini)
	analyzer := action.NewConversationAnalyzer()

	// Create both services
	actionService, err := action.NewActionService(fps, commandChan, analyzer)
	if err != nil {
		log.Fatalf("Failed to create action service: %v", err)
	}
	defer actionService.Stop()

	recordingService, err := action.NewRecordingService(fps, commandChan)
	if err != nil {
		log.Fatalf("Failed to create recording service: %v", err)
	}
	defer recordingService.Stop()

	// Create context for graceful shutdown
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

	// Start both services
	go func() {
		if err := actionService.Start(ctx); err != nil && err != context.Canceled {
			log.Printf("ActionService error: %v", err)
			cancel()
		}
	}()

	go func() {
		if err := recordingService.Start(ctx); err != nil && err != context.Canceled {
			log.Printf("RecordingService error: %v", err)
			cancel()
		}
	}()

	// Wait for services to start
	time.Sleep(500 * time.Millisecond)

	log.Println("=== Conversa System Started ===")
	log.Println("ActionService: Analyzing 5s buffers every 5 seconds")
	log.Println("RecordingService: Maintaining 15s buffer, recording on command")
	log.Println("Press Ctrl+C to stop")
	log.Println("")

	// Print stats periodically
	statsTicker := time.NewTicker(3 * time.Second)
	defer statsTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Check if we have a recording to export
			if recordingService.IsRecording() {
				log.Println("Stopping active recording...")
				cmd := action.NewCommand(action.CommandStopRecording)
				commandChan <- cmd
				time.Sleep(100 * time.Millisecond)
			}

			// Export recording if any
			recordingStats := recordingService.GetStats()
			if frameCount, ok := recordingStats["recording_frame_count"].(int); ok && frameCount > 0 {
				log.Println("Exporting recording...")
				timestamp := time.Now().Format("20060102_150405")
				videoPath := fmt.Sprintf("output/conversation_%s.mp4", timestamp)

				if err := recordingService.ExportRecording(videoPath); err != nil {
					log.Printf("Failed to export recording: %v", err)
				} else {
					log.Printf("Recording exported to: %s", videoPath)
				}
			} else {
				log.Println("No recording data to export")
			}

			log.Println("Shutdown complete")
			return

		case <-statsTicker.C:
			printStats(actionService, recordingService)
		}
	}
}

func printStats(actionService *action.ActionService, recordingService *action.RecordingService) {
	actionStats := actionService.GetStats()
	recordingStats := recordingService.GetStats()

	log.Println("--- Stats ---")
	log.Printf("  ActionService: %d frames (%.2fs) | Conversation: %v",
		actionStats["buffer_frame_count"],
		actionStats["buffer_span_seconds"],
		actionStats["conversation_active"])

	log.Printf("  RecordingService: Buffer=%d frames | Recording=%v | Recorded=%d frames",
		recordingStats["buffer_frame_count"],
		recordingStats["recording"],
		recordingStats["recording_frame_count"])

	if duration, ok := recordingStats["recording_duration_seconds"].(float64); ok && duration > 0 {
		log.Printf("  Recording duration: %.2fs", duration)
	}
	log.Println("")
}
