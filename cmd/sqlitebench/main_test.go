package main

import (
	"io"
	"testing"
)

func TestKnownOverlap(t *testing.T) {
	if err := run(t.TempDir(), 10000, io.Discard); err != nil {
		t.Fatal(err)
	}
}
