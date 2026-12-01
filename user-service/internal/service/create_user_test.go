package service

import (
	"strings"
	"testing"
)

func TestUserFieldLengthLimits(t *testing.T) {
	if !validName(strings.Repeat("я", 80)) || validName(strings.Repeat("я", 81)) {
		t.Fatal("name limit must count Unicode characters")
	}
	// Use a legal 64-character local part and DNS labels shorter than 64.
	email := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	if !validEmail(email) || validEmail(email+"d") {
		t.Fatal("expected a single address of at most 254 characters")
	}
}
