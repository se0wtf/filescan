package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/scanner"
	"golang.org/x/term"
)

func units(n uint64, rate bool) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	digits := 2
	if rate {
		digits = 1
	}
	for _, u := range []string{"kB", "MB", "GB", "TB", "PB", "EB"} {
		v /= 1000
		if math.Round(v*math.Pow10(digits)) < 1000*math.Pow10(digits) {
			return fmt.Sprintf("%.*f %s", digits, v, u)
		}
	}
	return ""
}

type observation struct {
	at           time.Time
	files, bytes uint64
}
type estimate struct {
	total  scanner.Summary
	bySize bool
	start  time.Time
	recent []observation
}

func (e *estimate) line(now observation, errors int64, width int) string {
	elapsed := now.at.Sub(e.start)
	for len(e.recent) > 1 && now.at.Sub(e.recent[1].at) >= 30*time.Second {
		e.recent = e.recent[1:]
	}
	first := e.recent[0]
	previous := e.recent[len(e.recent)-1]
	e.recent = append(e.recent, now)
	window := now.at.Sub(first.at).Seconds()
	if window <= 0 || elapsed <= 0 {
		return "Starting"
	}
	speed := float64(now.bytes-first.bytes) / window
	avg := float64(now.bytes) / elapsed.Seconds()
	files := fmt.Sprint(now.files)
	data := units(now.bytes, false)
	done, total, delta := now.files, uint64(e.total.Files), now.files-first.files
	basis := "files"
	if e.bySize {
		done, total, delta = now.bytes, e.total.Bytes, now.bytes-first.bytes
		basis = "bytes"
	}
	eta := ""
	if total > 0 && done < total && now.files <= uint64(e.total.Files) && errors == 0 {
		files += fmt.Sprintf("/~%d", e.total.Files)
		if e.bySize {
			data += "/~" + units(total, false)
		}
		eta = fmt.Sprintf(" ~%d%% %s", min(99, int(100*float64(done)/float64(total))), basis)
		moving := now.files > previous.files
		if e.bySize {
			moving = now.bytes > previous.bytes
		}
		if elapsed >= 5*time.Second && delta > 0 && moving {
			seconds := float64(total-done) * window / float64(delta)
			if seconds < 9e9 {
				eta += fmt.Sprintf(" ~%s left", time.Duration(math.Ceil(seconds))*time.Second)
			}
		}
	}
	recent, average := units(uint64(speed), true)+"/s", units(uint64(avg), true)+"/s avg"
	duration := elapsed.Truncate(time.Second).String()
	full := fmt.Sprintf("%s files, %d errors, %s read, %s recent, %s, %s elapsed%s", files, errors, data, recent, average, duration, eta)
	if width <= 0 || len(full) < width {
		return full
	}
	// Reserve space for the prediction and actual counts before optional details.
	compact := fmt.Sprintf("%d files%s", now.files, eta)
	if errors > 0 {
		compact += fmt.Sprintf(" %d errors", errors)
	}
	for _, item := range []string{units(now.bytes, false), average, recent + " recent", duration} {
		item = strings.Replace(item, " ", "", 1)
		if len(compact)+1+len(item) < width {
			compact += " " + item
		}
	}
	return compact
}

func terminalWidth() int {
	w, _, _ := term.GetSize(int(os.Stderr.Fd()))
	return w
}

func display(line string) {
	if w := terminalWidth(); w > 1 {
		if r := []rune(line); len(r) >= w {
			line = string(r[:w-1])
		}
		fmt.Fprintf(os.Stderr, "\r\033[K%s", line)
	} else {
		fmt.Fprintln(os.Stderr, line)
	}
}

func plan(ctx context.Context, s *catalog.Store, j *catalog.Job) (estimate, error) {
	var e estimate
	prev, err := s.Latest(ctx, j.Library.ID)
	if err != nil {
		return e, err
	}
	a, b := prev.Library.Root, j.Library.Root
	e.bySize = !j.Resumed() && (j.Mode == "full" || j.Mode == "incremental" && prev.ID == "")
	if prev.ID != "" && prev.Totals.Errors == 0 && a.FS == b.FS && a.Relative == b.Relative && a.Inode == b.Inode && prev.IncludeHidden == j.IncludeHidden && slices.Equal(prev.Exclude, j.Exclude) && slices.Equal(prev.Library.Exclusions, j.Library.Exclusions) {
		fmt.Fprintf(os.Stderr, "Estimating from previous snapshot (%s)\n", prev.Captured.Format("2006-01-02"))
		e.total = prev.Totals
	} else {
		fmt.Fprintln(os.Stderr, "Discovering eligible files…")
		scope := j.Scope
		scope.Mode = "quick"
		var count, size uint64
		last := time.Now()
		totals, err := scanner.Scan(ctx, j.Library, scope, func(r scanner.Record) error {
			if r.File != nil {
				count++
				size += r.File.Size
			}
			if time.Since(last) >= time.Second {
				display(fmt.Sprintf("Discovering %d files · %s", count, units(size, false)))
				last = time.Now()
				return j.Check(ctx)
			}
			return nil
		})
		if err != nil {
			return e, err
		}
		fmt.Fprintf(os.Stderr, "\nDiscovered %d files, %s\n", totals.Files, units(totals.Bytes, false))
		if totals.Errors == 0 {
			e.total = totals
		} else {
			fmt.Fprintln(os.Stderr, "Discovery incomplete. Continuing without an estimate.")
		}
	}
	if e.total.Bytes == 0 {
		e.bySize = false
	}
	return e, nil
}
