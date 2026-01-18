package action

import "time"

// CommandType represents the type of command sent between services
type CommandType string

const (
	// CommandStartRecording tells the recording service to start recording
	CommandStartRecording CommandType = "START_RECORDING"
	// CommandStopRecording tells the recording service to stop recording
	CommandStopRecording CommandType = "STOP_RECORDING"
)

// Command represents a command sent from ActionService to RecordingService
type Command struct {
	Type      CommandType
	Timestamp time.Time
	Metadata  map[string]interface{}
}

// NewCommand creates a new command with the given type
func NewCommand(cmdType CommandType) Command {
	return Command{
		Type:      cmdType,
		Timestamp: time.Now(),
		Metadata:  make(map[string]interface{}),
	}
}

// ConversationDetectionResult represents the result of analyzing a buffer
type ConversationDetectionResult struct {
	IsConversation bool
	Confidence     float64
	Reason         string
	Timestamp      time.Time
}
