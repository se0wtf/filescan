package comparison

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync/atomic"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/scanner"
)

// Each comparison owns a private temporary SQLite database. Only the
// extraction phase holds the catalog read snapshot. Indexing and matching
// continue after the WAL reader has been released.
const schema = `
PRAGMA temp_store=FILE;
PRAGMA journal_mode=OFF;
PRAGMA synchronous=OFF;
CREATE TABLE entry (
 id INTEGER PRIMARY KEY,side INTEGER,lib TEXT,scan TEXT,kind TEXT,
 path TEXT,match_path TEXT,norm_path TEXT,name TEXT,norm_name TEXT,ext TEXT,size INTEGER,b TEXT,md TEXT,physical TEXT,record TEXT
);`
const indexes = `
CREATE INDEX by_content ON entry(side,b,size);
CREATE INDEX by_path ON entry(side,match_path);
CREATE INDEX by_norm_path ON entry(side,norm_path);
CREATE INDEX by_name ON entry(side,name,size,b,md);
CREATE INDEX by_norm_name ON entry(side,norm_name,size,b,md);
CREATE INDEX by_md ON entry(side,md,size,b);
CREATE INDEX by_size ON entry(side,size,b,md);
CREATE INDEX by_kind ON entry(side,kind);
`

func extract(ctx context.Context, db *sql.DB, sel *catalog.Selection, progress *atomic.Int64) error {
	for _, side := range sel.Sides {
		for i := range side {
			if len(side[i].Folders) > 0 {
				side[i].SelectedTotals = new(scanner.Summary)
			}
		}
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO entry VALUES(NULL,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	err = sel.Stream(ctx, func(side int, h catalog.Snapshot, prefix string, r scanner.Record) error {
		key := r.Path
		if r.RawPath != nil {
			key = string(r.RawPath)
		}
		// Keep the full path for presentation, filtering and physical identity.
		relative := strings.TrimPrefix(key, prefix)
		if t := h.SelectedTotals; t != nil {
			switch r.Type {
			case "entry":
				t.Files++
				t.Bytes += r.File.Size
				if r.File.BLAKE3 == "" && r.File.MD5 != "" {
					t.Checksums++
				}
			case "error":
				t.Errors++
			case "excluded":
				t.Excluded++
			}
		}
		var f scanner.File
		if r.File != nil {
			f = *r.File
		}
		physical := h.ID + "/" + key
		if f.Inode != 0 && h.Library.Root.FS != "" {
			physical = fmt.Sprintf("%s:%d", h.Library.Root.FS, f.Inode)
		}
		raw, err := json.Marshal(r)
		if err != nil {
			return err
		}
		normPath := nfcKey(relative)
		base := path.Base(key)
		normName := nfcName(base)
		_, err = stmt.ExecContext(ctx, side, h.Library.ID, h.ID, r.Type, key, relative, normPath, base, normName, path.Ext(key), f.Size, f.BLAKE3, f.MD5, physical, string(raw))
		progress.Add(1)
		return err
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Evidence is evaluated per pair. Once both primary digests exist, neither
// a checksum nor a name can override a contradiction.
const primary = "(s.b!='' AND t.b!='')"
const secondary = "(s.md!='' AND t.md!='')"
const conflict = "(s.size!=t.size OR CASE WHEN " + primary + " THEN s.b!=t.b WHEN " + secondary + " THEN s.md!=t.md ELSE 0 END)"
const checksum = "(s.size=t.size AND NOT " + primary + " AND s.md!='' AND s.md=t.md)"
const probable = "(s.size=t.size AND NOT " + primary + " AND NOT " + secondary + " AND s.norm_name=t.norm_name)"

// NFC-normalized path matching. Raw path equality always takes precedence.
// Normalized keys are a fallback used only when no raw path match exists and
// no snapshot on either side collapses distinct raw spellings onto the same
// key. When multiple distinct raw paths in one snapshot normalize to the same
// path, the match is ambiguous and flagged as unresolved rather than
// inventing a structural match. Case folding is never applied here; it is
// confined to duplicate-name suggestions during registration.
//
// The subquery alias c keeps these predicates usable from both the analyze
// query and the copy edges query, which join target entries as t.

// noRawMatch: no entry on the other side shares the exact raw path.
const noRawMatch = `NOT EXISTS(SELECT 1 FROM entry r INDEXED BY by_path WHERE r.side=1-s.side AND r.match_path=s.match_path AND r.kind='entry')`

// targetSpellings: distinct raw spellings on the other side sharing s's
// normalized path. Repeated copies of one spelling across snapshots or
// libraries count once; rows are never counted directly.
const targetSpellings = `(SELECT count(DISTINCT c.match_path) FROM entry c INDEXED BY by_norm_path WHERE c.side=1-s.side AND c.norm_path=s.norm_path AND c.kind='entry')`

// targetCollision: one snapshot on the other side holds two or more distinct
// raw spellings that share s's normalized path.
const targetCollision = `EXISTS(SELECT 1 FROM entry c INDEXED BY by_norm_path WHERE c.side=1-s.side AND c.norm_path=s.norm_path AND c.kind='entry' GROUP BY c.scan HAVING count(DISTINCT c.match_path)>1)`

// sourceCollision: s's own snapshot holds another distinct raw spelling
// sharing its normalized path, so a normalized match could let one target
// entry satisfy two source observations.
const sourceCollision = `EXISTS(SELECT 1 FROM entry c INDEXED BY by_norm_path WHERE c.side=s.side AND c.scan=s.scan AND c.norm_path=s.norm_path AND c.match_path!=s.match_path AND c.kind='entry')`

// sideCollision: any snapshot on s's own side holds another distinct raw
// spelling sharing its normalized path. Copy pairing uses this stricter form
// so one target unit can never satisfy two source units from independent
// path groups.
const sideCollision = `EXISTS(SELECT 1 FROM entry c INDEXED BY by_norm_path WHERE c.side=s.side AND c.norm_path=s.norm_path AND c.match_path!=s.match_path AND c.kind='entry')`

// normUnambiguous: a normalized fallback match is allowed: no snapshot on
// either side collapses distinct spellings onto this key and at least one
// entry on the other side shares it.
const normUnambiguous = `NOT ` + targetCollision + ` AND NOT ` + sourceCollision + ` AND ` + targetSpellings + `>=1`

// normAmbiguous: no raw match and a snapshot on either side collapses
// distinct raw spellings onto the normalized path.
const normAmbiguous = noRawMatch + ` AND (` + targetCollision + ` OR ` + sourceCollision + `)`

// normMatch returns an EXISTS subquery for an unambiguous normalized path
// match with additional conditions on the matching entry.
func normMatch(conds string) string {
	return `EXISTS(SELECT 1 FROM entry t INDEXED BY by_norm_path WHERE t.side=1-s.side AND t.norm_path=s.norm_path AND t.kind='entry' AND ` + conds + `)`
}

// pathMatch returns an EXISTS subquery that prefers raw path equality and
// falls back to an unambiguous normalized path match.
func pathMatch(conds string) string {
	return `(` +
		`EXISTS(SELECT 1 FROM entry t INDEXED BY by_path WHERE t.side=1-s.side AND t.match_path=s.match_path AND t.kind='entry' AND ` + conds + `)` +
		` OR (` + noRawMatch + ` AND ` + normUnambiguous + ` AND ` + normMatch(conds) + `)` +
		`)`
}

// pathExists returns true when any entry on the other side matches by raw or
// unambiguous normalized path.
const pathExists = `(` +
	`EXISTS(SELECT 1 FROM entry t INDEXED BY by_path WHERE t.side=1-s.side AND t.match_path=s.match_path AND t.kind='entry')` +
	` OR (` + noRawMatch + ` AND ` + normUnambiguous + `)` +
	`)`

// Separate digest-present and digest-absent probes so a large group of
// identical files does not require checking every peer for a weaker match.
var analyze = `
CREATE TABLE fact AS SELECT s.id,
 s.b!='' AND EXISTS(SELECT 1 FROM entry t WHERE t.side=1-s.side AND t.b=s.b AND t.size=s.size) verified,
 s.b!='' AND ` + pathMatch(`t.b=s.b AND t.size=s.size`) + ` exact,
 ` + pathMatch(conflict) + ` modified,
 NOT ` + pathExists + ` AND NOT (` + normAmbiguous + `) absent,
 ` + pathMatch(`NOT `+primary+` AND NOT `+conflict) + ` path_uncertain,
 ` + normAmbiguous + ` norm_ambiguous,
 s.b!='' AND EXISTS(SELECT 1 FROM entry t WHERE t.side=s.side AND t.b=s.b AND t.size=s.size AND t.id!=s.id) duplicate,
 s.b!='' AND NOT EXISTS(SELECT 1 FROM entry t WHERE t.side=s.side AND t.b=s.b AND t.size=s.size AND t.id<s.id) representative,
 EXISTS(SELECT 1 FROM entry t WHERE t.side=1-s.side AND t.kind='error') target_error,
 CASE WHEN s.b='' THEN 1
 WHEN s.md='' THEN EXISTS(SELECT 1 FROM entry t INDEXED BY by_size WHERE t.side=1-s.side AND t.size=s.size AND t.b='' AND t.kind='entry')
 ELSE EXISTS(SELECT 1 FROM entry t INDEXED BY by_size WHERE t.side=1-s.side AND t.size=s.size AND t.b='' AND t.md IN ('',s.md) AND t.kind='entry')
 END uncertain,
 CASE WHEN s.md='' THEN 0
 WHEN s.b='' THEN EXISTS(SELECT 1 FROM entry t INDEXED BY by_md WHERE t.side=1-s.side AND t.size=s.size AND t.md=s.md)
 ELSE EXISTS(SELECT 1 FROM entry t INDEXED BY by_md WHERE t.side=1-s.side AND t.size=s.size AND t.md=s.md AND t.b='')
 END checksum,
 CASE WHEN s.b!='' AND s.md!='' THEN
 (SELECT count(*) FROM (SELECT 1 FROM entry t INDEXED BY by_norm_name WHERE t.side=1-s.side AND t.norm_name=s.norm_name AND t.size=s.size AND t.b='' AND t.md='' AND t.kind='entry' LIMIT 2))
 ELSE (SELECT count(*) FROM (SELECT 1 FROM entry t INDEXED BY by_norm_name WHERE t.side=1-s.side AND t.kind='entry' AND ` + probable + ` LIMIT 2)) END probable
 FROM entry s WHERE s.kind='entry';
CREATE UNIQUE INDEX facts ON fact(id);
CREATE VIEW evidence AS SELECT e.*,f.verified,f.exact,f.modified,f.duplicate,f.representative,f.absent,f.path_uncertain,
 f.norm_ambiguous,
 f.checksum,f.probable,f.target_error,f.uncertain,
 NOT f.verified AND NOT(f.uncertain OR f.target_error OR f.norm_ambiguous) missing,
 NOT f.verified AND (f.uncertain OR f.target_error OR f.norm_ambiguous) unverified,
 NOT f.verified AND (f.uncertain OR f.target_error OR f.norm_ambiguous) AND (f.absent OR f.norm_ambiguous) missing_path_unknown
 FROM entry e LEFT JOIN fact f USING(id);

-- Keep a narrow, path-ordered index for the main review screens. A path
-- can be both modified and missing. Keep it once and preserve both flags.
CREATE TABLE review (
 side INTEGER,path TEXT,lib TEXT,id INTEGER,name TEXT,ext TEXT,size INTEGER,
 missing INTEGER,missing_path_unknown INTEGER,modified INTEGER,
 PRIMARY KEY(side,path,lib,id)
) WITHOUT ROWID;
INSERT INTO review
 SELECT side,path,lib,id,name,ext,size,missing,missing_path_unknown,modified
 FROM evidence WHERE missing OR missing_path_unknown OR modified;
`

type Amount struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}
type Summary struct {
	MissingFiles Amount `json:"missing_files"`
	Copies       Amount `json:"copies"`
	CopyShort    Amount `json:"copy_short"`
	CopyUnknown  Amount `json:"copy_unknown"`
	ExactShort   Amount `json:"exact_short"`
	ExactUnknown Amount `json:"exact_unknown"`

	Unhashed           Amount `json:"unhashed"`
	MissingPathUnknown Amount `json:"missing_path_unknown"`
	Unverified         Amount `json:"unverified"`
	Modified           Amount `json:"modified"`
	Checksum           Amount `json:"checksum"`
	Probable           Amount `json:"probable"`
	Errors             Amount `json:"errors"`

	Contents     Amount   `json:"contents"`
	Verified     Amount   `json:"verified"`
	Missing      Amount   `json:"missing"`
	CountPercent *float64 `json:"count_percent"`
	BytePercent  *float64 `json:"byte_percent"`
}

func ratio(a, b int64) *float64 {
	if b == 0 {
		return nil
	}
	v := 100 * float64(a) / float64(b)
	return &v
}
func summarize(ctx context.Context, db *sql.DB, side int) (Summary, error) {
	var s Summary
	// Distinct-content metrics use one representative. Path findings count
	// observations, so they can be filtered without changing the denominator.
	groups := []struct {
		where string
		total *Amount
	}{
		{"missing", &s.MissingFiles}, {"representative", &s.Contents}, {"representative AND verified", &s.Verified}, {"representative AND missing", &s.Missing},
		{"kind='entry' AND b=''", &s.Unhashed}, {"missing_path_unknown", &s.MissingPathUnknown}, {"unverified", &s.Unverified},
		{"modified", &s.Modified}, {"checksum AND NOT verified", &s.Checksum}, {"probable AND NOT (verified OR checksum)", &s.Probable},
		{"kind='error'", &s.Errors},
		{"is_copy", &s.Copies}, {"copy_short", &s.CopyShort}, {"copy_unknown", &s.CopyUnknown},
		{"exact_short", &s.ExactShort}, {"exact_unknown", &s.ExactUnknown},
	}
	var fields []string
	var args []any
	for _, g := range groups {
		fields = append(fields, "count(*) FILTER(WHERE "+g.where+"),coalesce(sum(size) FILTER(WHERE "+g.where+"),0)")
		args = append(args, &g.total.Count, &g.total.Bytes)
	}
	err := db.QueryRowContext(ctx, "SELECT "+strings.Join(fields, ",")+" FROM result WHERE side=?", side).Scan(args...)
	s.CountPercent = ratio(s.Verified.Count, s.Contents.Count)
	s.BytePercent = ratio(s.Verified.Bytes, s.Contents.Bytes)
	return s, err
}
func (s Summary) outcome(mode string) string {
	if s.Missing.Count > 0 || mode == "copy" && s.CopyShort.Count > 0 || mode == "exact" && s.ExactShort.Count > 0 {
		return "incomplete"
	}
	if s.Errors.Count+s.Unverified.Count > 0 || mode == "copy" && s.CopyUnknown.Count > 0 || mode == "exact" && s.ExactUnknown.Count > 0 {
		return "inconclusive"
	}
	if s.Contents.Count == 0 {
		return "empty"
	}
	return "verified"
}
