package scanner_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/se0wtf/filescan/internal/scanner"
)

func TestBenchmarkScopeAndTrials(t *testing.T) {
	l := tree(t, map[string]string{"a": "one", "sub/b": "two", ".hidden": "hidden", "ignored": "skip", "x.tmp": "exclude", "empty": ""})
	l.Exclusions = []string{"ignored"}
	scope := scanner.Scope{Exclude: []string{"*.tmp"}}
	result, err := scanner.Benchmark(t.Context(), l, scope)
	if err != nil {
		t.Fatal(err)
	}
	var counts []int
	for _, trial := range result.Trials {
		counts = append(counts, trial.Workers)
	}
	if result.Bytes != 6 || result.Files != 2 || !slices.Equal(counts, []int{1, 2, 2, 1}) {
		t.Fatal(result)
	}
	scope.Exclude = append(scope.Exclude, "sub")
	if _, err := scanner.Benchmark(t.Context(), l, scope); err == nil {
		t.Fatal("recommended on one file")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := scanner.Benchmark(ctx, l, scope); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestBenchmarkFileLimit(t *testing.T) {
	l := tree(t, nil)
	for i := range 260 {
		if err := os.WriteFile(filepath.Join(l.Root.Path, fmt.Sprint(i)), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := scanner.Benchmark(t.Context(), l, scanner.Scope{})
	if err != nil || result.Files != 256 || result.Bytes != 256 || len(result.Trials) != 8 {
		t.Fatal(result, err)
	}
}
