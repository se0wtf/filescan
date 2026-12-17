package scanner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/se0wtf/filescan/internal/library"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Trace an isolated copy of the test binary. Inotify catches actual mutations,
// while this check also sees refused opens and failed metadata changes.
func TestSourceSyscalls(t *testing.T) {
	if root := os.Getenv("FILESCAN_TEST_TRACE_ROOT"); root != "" {
		r, err := library.Inspect(root)
		if err != nil {
			t.Fatal(err)
		}
		l := library.Library{Root: r, Kind: "local"}
		for _, mode := range []string{"full", "quick"} {
			_, totals := collect(t, l, scanner.Scope{Mode: mode})
			if totals.Files != 1 || totals.Errors != 0 {
				t.Fatal(totals)
			}
		}
		return
	}
	tracer, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("strace unavailable")
	}
	l := tree(t, map[string]string{"folder/item": "contents"})
	log := filepath.Join(t.TempDir(), "trace")
	cmd := exec.Command(tracer, "-f", "-qq", "-yy", "-s", "4096", "-e", "trace=%file,ftruncate,fchmod,fchown,fsetxattr,fremovexattr,fallocate", "-o", log, os.Args[0], "-test.run=^TestSourceSyscalls$")
	cmd.Env = append(os.Environ(), "FILESCAN_TEST_TRACE_ROOT="+l.Root.Path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	mutating := regexp.MustCompile(`O_(WRONLY|RDWR|CREAT|TRUNC|APPEND|TMPFILE)| (creat|f?truncate|[lf]?chmod|[lf]?chown|mkdir|rmdir|rename|unlink|link|symlink|mknod|utime|futime|[lf]?setxattr|[lf]?removexattr|fallocate)[a-z0-9]*\(`)
	observed := false
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, l.Root.Path) {
			continue
		}
		if strings.Contains(line, "/folder/item>") {
			observed = true
		}
		if mutating.MatchString(line) {
			t.Fatalf("source mutation attempted: %s", line)
		}
	}
	if !observed {
		t.Fatal("trace missed source")
	}
}
