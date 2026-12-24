package utils

import (
	"strings"
	"testing"
)

func TestValidateTaskID(t *testing.T) {
	if a, b := GenerateTaskID(), GenerateTaskID(); a == b || len(a) != 36 {
		t.Fatal("任务 ID 应为独立的随机 UUID")
	}
	if err := ValidateTaskID(GenerateTaskID()); err != nil {
		t.Fatalf("generated task ID should be valid: %v", err)
	}
	if err := ValidateTaskID("550e8400-e29b-41d4-a716-446655440000"); err != nil {
		t.Fatalf("UUID task ID should be valid: %v", err)
	}
	invalid := []string{
		"",
		"../outside",
		"a/../../etc",
		"foo\\bar",
		"id with space",
		strings.Repeat("a", 129),
	}
	for _, id := range invalid {
		if err := ValidateTaskID(id); err == nil {
			t.Fatalf("expected error for %q", id)
		}
	}
}
