package main

import (
	"strings"
	"testing"
	"time"

	"github.com/se0wtf/filescan/internal/scanner"
)

func TestDecimalUnits(t *testing.T) {
	for _, tc := range []struct {
		n    uint64
		rate bool
		want string
	}{
		{0, false, "0 B"}, {999, true, "999 B"}, {1000, false, "1.00 kB"}, {999999, false, "1.00 MB"},
		{6297962076, false, "6.30 GB"}, {157445489, true, "157.4 MB"}, {40000000000000, false, "40.00 TB"}, {^uint64(0), false, "18.45 EB"},
	} {
		if got := units(tc.n, tc.rate); got != tc.want {
			t.Errorf("%d: %s, want %s", tc.n, got, tc.want)
		}
	}
}

func TestEstimate(t *testing.T) {
	start := time.Unix(100, 0)
	e := estimate{start: start, bySize: true, total: scanner.Summary{Files: 10, Bytes: 1000}, recent: []observation{{at: start}}}
	check := func(s int, files, b uint64, width int, want, omit string) {
		t.Helper()
		got := e.line(observation{start.Add(time.Duration(s) * time.Second), files, b}, 0, width)
		if !strings.Contains(got, want) || strings.Contains(got, omit) || width > 0 && len(got) >= width {
			t.Errorf("at %d: %q, wanted %q without %q", s, got, want, omit)
		}
	}
	check(1, 0, 50, 0, "~5% bytes", "left")
	check(5, 0, 250, 80, "~15s left", "100%")
	check(6, 0, 250, 0, "avg", "left")
	check(36, 1, 550, 0, "10 B/s recent", "100%")
	check(37, 2, 1001, 0, "2 files", "~")
	e.bySize = false
	check(38, 9, 1001, 80, "~90% files", "100%")
	check(39, 10, 1001, 0, "10 files", "left")
	check(40, 11, 1001, 0, "11 files", "%")
	e.total = scanner.Summary{}
	check(41, 12, 1001, 0, "avg", "~")
}

func TestSmallestNearBest(t *testing.T) {
	trials := []scanner.Trial{{Workers: 1, Duration: 110}, {Workers: 2, Duration: 105}, {Workers: 4, Duration: 100}}
	if n := recommend(trials); n != 2 {
		t.Fatal(n)
	}
	trials[0].Duration = 100
	if n := recommend(trials); n != 1 {
		t.Fatal(n)
	}
}
