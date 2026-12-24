package utils

import (
	"fmt"

	"github.com/google/uuid"
)

func GenerateTaskID() string { return uuid.NewString() }

const maxTaskIDLen = 128

// ValidateTaskID reports whether taskID is safe to embed in file names and
// Redis keys: non-empty, bounded, and only [A-Za-z0-9_-] (no separators or "..").
func ValidateTaskID(taskID string) error {
	if taskID == "" {
		return fmt.Errorf("task ID cannot be empty")
	}
	if len(taskID) > maxTaskIDLen {
		return fmt.Errorf("task ID too long")
	}
	for i := 0; i < len(taskID); i++ {
		c := taskID[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return fmt.Errorf("task ID contains invalid character")
	}
	return nil
}
