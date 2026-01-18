# Conversa - Intelligent Conversation Recording System

A Go-based intelligent recording system that automatically detects conversations and records them. The system uses two coordinated services: an **ActionService** that analyzes 5-second buffers for conversation detection, and a **RecordingService** that maintains a 15-second buffer and records when commanded.

## Features

- **Automatic Conversation Detection**: Analyzes video buffers every 5 seconds using AI (mock Gemini Flash)
- **Smart Recording**: Starts recording when conversation is detected, includes 15s of pre-buffer
- **Dual Service Architecture**:
  - ActionService: 5-second rolling buffer with conversation analysis
  - RecordingService: 15-second buffer that captures on command
- **Thread-Safe**: Concurrent operations handled safely across both services
- **Real-time Stats**: Monitor buffer status and recording state
- **Graceful Export**: Automatically exports recordings on shutdown

## Architecture

### System Flow

```
1. Both services capture from webcam independently
2. ActionService analyzes 5s buffer every 5 seconds
3. If conversation detected → sends START command to RecordingService
4. RecordingService starts recording (includes 15s buffer before START)
5. If no conversation → sends STOP command
6. On shutdown → exports final recording
```

### Components

#### Core Services
- **ActionService** ([action/action_service.go](action/action_service.go)):
  - Maintains 5-second rolling buffer
  - Analyzes buffer every 5 seconds for conversation
  - Sends START/STOP commands to RecordingService

- **RecordingService** ([action/recording_service.go](action/recording_service.go)):
  - Maintains 15-second rolling buffer
  - Listens for START/STOP commands
  - Records continuously when active
  - Exports recordings to MP4

#### Supporting Components
- **RingBuffer** ([action/ring_buffer.go](action/ring_buffer.go)): Thread-safe circular buffer with time-based expiration
- **ConversationAnalyzer** ([action/analyzer.go](action/analyzer.go)): Mock Gemini Flash API for conversation detection
- **Command System** ([action/command.go](action/command.go)): Inter-service communication protocol
- **Coordinator** ([cmd/conversa/main.go](cmd/conversa/main.go)): Orchestrates both services

#### Legacy Service
- **CaptureService** ([action/capture.go](action/capture.go)): Original single-service implementation

## Prerequisites

- Go 1.25+
- OpenCV 4.x
- macOS (tested on Apple Silicon)

## Installation

Dependencies should already be installed. If not:

```bash
brew install go opencv
make install-deps
```

## Usage

### Run the Conversa System

```bash
make run
```

The system will:
1. Start both ActionService and RecordingService
2. Analyze 5-second buffers every 5 seconds
3. Automatically start/stop recording based on conversation detection
4. Print stats every 3 seconds
5. On Ctrl+C, export any active recording to `output/conversation_<timestamp>.mp4`

### Example Output

```
=== Conversa System Started ===
ActionService: Analyzing 5s buffers every 5 seconds
RecordingService: Maintaining 15s buffer, recording on command

--- Stats ---
  ActionService: 150 frames (5.00s) | Conversation: false
  RecordingService: Buffer=450 frames | Recording=false | Recorded=0 frames

ActionService: Conversation DETECTED (confidence: 88.89%, reason: Interactive discussion detected)
RecordingService: START command received
RecordingService: Started recording (included 450 buffered frames)

--- Stats ---
  ActionService: 150 frames (5.00s) | Conversation: true
  RecordingService: Buffer=450 frames | Recording=true | Recorded=552 frames
  Recording duration: 18.36s
```

### Run Legacy Service

The original single-service implementation is still available:

```bash
make run-old
```

### Clean Build Artifacts

```bash
make clean
```

## Configuration

### Adjust Detection Settings

Edit [action/analyzer.go](action/analyzer.go#L18) to change detection threshold:

```go
detectionThreshold: 0.7  // 70% confidence threshold
```

### Adjust FPS

Edit [cmd/conversa/main.go](cmd/conversa/main.go#L17):

```go
fps := 30  // Frames per second
```

## Mock Conversation Detection

The system includes a mock conversation analyzer that simulates Gemini Flash API calls:

- **Pattern**: No conversation for 15s → Conversation for 25s → No conversation (repeats)
- **Confidence**: Randomized within realistic ranges (75-95% for conversation, 30-60% for no conversation)
- **Reasons**: Randomly selected realistic detection reasons

### Replacing with Real Gemini Flash

To use actual Gemini Flash API, implement `AnalyzeWithGeminiFlash()` in [action/analyzer.go](action/analyzer.go#L71):

```go
// 1. Extract audio from frames or receive separate audio buffer
// 2. Prepare API request with audio/video data
// 3. Call Gemini Flash API:
//    POST https://generativelanguage.googleapis.com/v1/models/gemini-2.0-flash:generateContent
// 4. Parse response for conversation indicators
// 5. Return ConversationDetectionResult
```

## Implementation Details

### Ring Buffer

Time-based circular buffer with automatic cleanup:
- O(1) insertion and retrieval
- Removes frames older than buffer duration
- Cleanup relative to most recent frame (not wall clock)
- Thread-safe with RWMutex

### Frame Storage

Frames stored as JPEG-encoded bytes:
- Minimizes memory usage
- Maintains good quality
- Includes timestamp and dimensions
- Properly copied to avoid memory corruption

### Service Communication

Command channel for inter-service messaging:
- Buffered channel (capacity: 10)
- Command types: START_RECORDING, STOP_RECORDING
- Includes metadata (confidence, reason, etc.)
- Non-blocking sends

### Recording Behavior

When START command received:
1. Captures all 450 frames from 15s buffer
2. Continues recording new frames
3. On STOP: Stops adding new frames (keeps existing data)
4. On export: Creates H.264 MP4 from all frames

## Project Structure

```
.
├── action/
│   ├── ring_buffer.go         # Circular buffer implementation
│   ├── action_service.go      # 5s buffer + conversation detection
│   ├── recording_service.go   # 15s buffer + command-based recording
│   ├── analyzer.go            # Mock Gemini conversation detection
│   ├── command.go             # Inter-service command protocol
│   └── capture.go             # Legacy capture service
├── cmd/
│   ├── conversa/
│   │   └── main.go           # New dual-service coordinator
│   └── action-service/
│       └── main.go           # Legacy single-service entry point
├── output/                    # Recordings (created at runtime)
├── Makefile                  # Build automation
└── README.md                 # This file
```

## Test Results

From a 30-second test run:
- **Detection**: Conversation detected at ~15s mark (88.89% confidence)
- **Recording**: Started with 15s pre-buffer (450 frames)
- **Duration**: 28.33 seconds total (15s buffer + 13.33s live)
- **Output**: 7.7MB MP4 file at 1280x720, H.264, 30fps

## Future Enhancements

- Real Gemini Flash API integration
- Audio capture and analysis (currently video-only)
- WebRTC integration for remote streaming
- Multi-camera support
- Cloud storage integration
- Real-time transcription
- Speaker diarization

## License

MIT
