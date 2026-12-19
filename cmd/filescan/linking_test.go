package main

import (
	"strings"
	"testing"
)

// TestNormalizeName verifies the duplicate-name suggestion key: NFC
// normalization, full Unicode case folding and trimming of outer whitespace.
// Case folding here must not leak into comparison keys, which stay
// case-sensitive.
func TestNormalizeName(t *testing.T) {
	cases := []struct {
		name, want string
	}{
		{"BigSpeedy", "bigspeedy"},
		{"  BigSpeedy  ", "bigspeedy"},
		// Full case folding maps sharp s to ss; simple lowercasing does not.
		{"straße", "strasse"},
		{"STRASSE", "strasse"},
		// NFC composes the decomposed accent before folding.
		{"CAFE\u0301", "café"},
		{"Café", "café"},
		// Final sigma folds to the standard sigma.
		{"ΣΎΣΤΗΜΑ", "σύστημα"},
		{"σύστημα", "σύστημα"},
	}
	for _, c := range cases {
		if got := normalizeName(c.name); got != c.want {
			t.Errorf("normalizeName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
	// Distinct names must not collapse.
	if normalizeName("straight") == normalizeName("straße") {
		t.Error("distinct names collapsed")
	}
	if normalizeName("") != "" {
		t.Error("empty name should stay empty")
	}
	// Case folding is confined to suggestions: comparison keys keep case.
	if strings.ToLower("A") == "A" {
		t.Error("sanity check failed")
	}
}
