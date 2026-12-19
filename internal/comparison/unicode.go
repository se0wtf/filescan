package comparison

import (
	"path"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// nfcKey computes the case-sensitive NFC normalization of a path for
// comparison purposes. Invalid UTF-8 byte sequences retain bytewise
// identity (the raw bytes are returned unchanged). Each path component
// is normalized independently so that normalization never crosses
// directory boundaries.
func nfcKey(raw string) string {
	if !utf8.ValidString(raw) {
		return raw
	}
	if norm.NFC.String(raw) == raw {
		return raw
	}
	// Normalize each component independently.
	parts := strings.Split(raw, "/")
	for i, part := range parts {
		parts[i] = norm.NFC.String(part)
	}
	return strings.Join(parts, "/")
}

// nfcName computes the NFC normalization of a basename.
func nfcName(raw string) string {
	if !utf8.ValidString(raw) {
		return raw
	}
	return norm.NFC.String(raw)
}

// splitNormalized splits a raw path into its normalized form and reports
// whether normalization changed anything.
func splitNormalized(raw string) (normalized string, changed bool) {
	n := nfcKey(raw)
	return n, n != raw
}

// baseName returns the basename of a path, handling both slash and
// backslash separators for cross-platform compatibility.
func baseName(p string) string {
	return path.Base(p)
}

// DetectCollisions finds groups of distinct raw paths within one snapshot
// that normalize to the same NFC key. These are ambiguous normalized matches
// that must be flagged as unresolved rather than inventing a structural match.
// Returns a map of normalized key to the count of distinct raw paths.
func DetectCollisions(entries []struct {
	Scan    string
	RawPath string
}) map[string]int {
	seen := make(map[string]map[string]bool)
	for _, e := range entries {
		key := e.Scan + "\x00" + nfcKey(e.RawPath)
		if seen[key] == nil {
			seen[key] = make(map[string]bool)
		}
		seen[key][e.RawPath] = true
	}
	collisions := make(map[string]int)
	for key, raws := range seen {
		if len(raws) > 1 {
			collisions[key] = len(raws)
		}
	}
	return collisions
}
