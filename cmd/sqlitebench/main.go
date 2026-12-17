// Command sqlitebench measures catalog queries on disposable generated data.
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/zeebo/blake3"
	_ "modernc.org/sqlite"
)

func main() {
	rows := flag.Int("rows", 10000000, "total rows, multiple of 10000")
	flag.Parse()
	dir, err := os.MkdirTemp(".", "sqlitebench-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err = run(dir, *rows, os.Stdout); err != nil {
		panic(err)
	}
}

func digest(i int) []byte {
	d := blake3.Sum256([]byte(fmt.Sprintf("filescan-seed-83-%d", i)))
	return d[:]
}

func size(p string) int64 {
	if s, e := os.Stat(p); e == nil {
		return s.Size()
	}
	return 0
}

func run(dir string, rows int, out io.Writer) error {
	if rows < 10000 || rows%10000 != 0 {
		return fmt.Errorf("rows must be a positive multiple of 10000")
	}
	path := filepath.Join(dir, "bench.db")
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=cache_size(-32768)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	var version string
	if err = db.QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
		return err
	}
	fmt.Fprintf(out, "SQLite %s, seed=83 rows=%d\n", version, rows)
	_, err = db.Exec(`PRAGMA journal_mode=WAL; CREATE TABLE entry(library INTEGER, path TEXT, bytes INTEGER, mtime INTEGER, digest BLOB);`)
	if err != nil {
		return err
	}
	// 90% unique per side. Library 2 shifts the key range by 10%.
	n := rows / 2
	insert := "INSERT INTO entry VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,?,?,?),", 100), ",")
	batch := func(lib, base, count int) error {
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		args := make([]any, 0, 500)
		for i := base; i < base+count; i++ {
			k := i%(9*n/10) + (lib-1)*n/10
			name := "photo"
			if i%1000 == 0 {
				name = "holiday"
			}
			args = append(args, lib, fmt.Sprintf("album/%04d/%s-%09d.jpg", i/1000, name, i), 4096+k, 1700000000+i, digest(k))
			if len(args) == 500 {
				if _, e = tx.Exec(insert, args...); e != nil {
					return e
				}
				args = args[:0]
			}
		}
		return tx.Commit()
	}
	start := time.Now()
	for lib := 1; lib <= 2; lib++ {
		for i := 0; i < n; i += 10000 {
			if err = batch(lib, i, min(n-i, 10000)); err != nil {
				return err
			}
			if (i+10000)%1000000 == 0 {
				fmt.Fprintf(out, "loaded %d in %v\n", (lib-1)*n+i+10000, time.Since(start))
			}
		}
	}
	checkpoint := func() error { _, e := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); return e }
	if err = checkpoint(); err != nil {
		return err
	}
	raw := size(path)
	fmt.Fprintf(out, "load %.0f rows/s\n", float64(rows)/time.Since(start).Seconds())
	start = time.Now()
	if _, err = db.Exec("CREATE INDEX by_content ON entry(library,digest); CREATE INDEX by_path ON entry(library,path); ANALYZE;"); err != nil {
		return err
	}
	if err = checkpoint(); err != nil {
		return err
	}
	fmt.Fprintf(out, "index time=%v data=%d indexes+stats=%d\n", time.Since(start), raw, size(path)-raw)
	queries := []struct {
		name, sql string
		arg       any
		want      int
	}{
		{"hit", "SELECT count(*) FROM entry WHERE library=1 AND digest=?", digest(1), 2},
		{"miss", "SELECT count(*) FROM entry WHERE library=1 AND digest=?", digest(n + 1), 0},
		{"substring", "SELECT count(*) FROM entry WHERE library=1 AND path LIKE ?", "%holiday%", n / 1000},
		{"unique", "SELECT count(DISTINCT digest) FROM entry WHERE library=?", 1, 9 * n / 10},
		{"missing", "SELECT count(DISTINCT a.digest) FROM entry a WHERE a.library=1 AND NOT EXISTS (SELECT 1 FROM entry b WHERE b.library=? AND b.digest=a.digest)", 2, n / 10},
	}
	for _, q := range queries {
		rs, e := db.Query("EXPLAIN QUERY PLAN "+q.sql, q.arg)
		if e != nil {
			return e
		}
		for rs.Next() {
			var a, b, c int
			var detail string
			if e = rs.Scan(&a, &b, &c, &detail); e != nil {
				rs.Close()
				return e
			}
			fmt.Fprintln(out, q.name, detail)
		}
		if e = rs.Err(); e != nil {
			return e
		}
	}
	measure := func(label string) error {
		for _, q := range queries {
			t := time.Now()
			var got int
			if e := db.QueryRow(q.sql, q.arg).Scan(&got); e != nil {
				return e
			}
			if got != q.want {
				return fmt.Errorf("%s got %d want %d", q.name, got, q.want)
			}
			fmt.Fprintf(out, "%s %s count=%d elapsed=%v wal=%d\n", label, q.name, got, time.Since(t), size(path+"-wal"))
		}
		return nil
	}
	if err = measure("idle"); err != nil {
		return err
	}
	stop := make(chan struct{})
	done := make(chan error, 1)
	ready := make(chan struct{})
	start = time.Now()
	go func() {
		for i := 0; ; i += 1000 {
			if e := batch(3, i, 1000); e != nil {
				if i == 0 {
					close(ready)
				}
				done <- e
				return
			}
			if i == 0 {
				close(ready)
			}
			select {
			case <-stop:
				fmt.Fprintf(out, "concurrent rows=%d rate=%.0f rows/s wal=%d\n", i+1000, float64(i+1000)/time.Since(start).Seconds(), size(path+"-wal"))
				done <- nil
				return
			default:
			}
		}
	}()
	<-ready
	err = measure("busy")
	close(stop)
	if e := <-done; e != nil {
		return e
	}
	var usage syscall.Rusage
	if e := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); e != nil {
		return e
	}
	fmt.Fprintf(out, "peak RSS=%d KiB\n", usage.Maxrss)
	return err
}
