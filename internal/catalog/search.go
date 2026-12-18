package catalog

import (
	"context"
	"database/sql"
	"strings"

	"github.com/se0wtf/filescan/internal/scanner"
)

type Filter struct {
	Name, Path, Extension, Digest string
	Directory, Library, Snapshot  string
	MinSize, MaxSize, From, Until *int64
	History                       bool
}

type Observation struct {
	scanner.Record
	Library     string `json:"library_id"`
	LibraryName string `json:"library_name"`
	Snapshot    string `json:"snapshot_id"`
	First       string `json:"first_seen"`
	Last        string `json:"last_seen"`
	Captured    string `json:"captured_at"`
	Current     bool   `json:"current"`
}

const observationFields = `v.record,p.proof,p.start,v.first_seen,s.library,l.name,s.id,
 s.completed,json_extract(s.header,'$.captured_at'),s.seq=(SELECT max(seq) FROM snapshots WHERE library=s.library)`
const proofJoin = ` proofs p ON p.library=v.library AND p.path=v.path
 AND p.start<=s.seq AND (p.stop IS NULL OR p.stop>s.seq) AND json_extract(s.header,'$.mode')!='quick' `

func readObservation(row interface{ Scan(...any) error }) (Observation, error) {
	var o Observation
	var record string
	var seq int64
	var proof sql.NullString
	var start sql.NullInt64
	err := row.Scan(&seq, &record, &proof, &start, &o.First, &o.Library, &o.LibraryName, &o.Snapshot, &o.Last, &o.Captured, &o.Current)
	if err == nil {
		o.Record, err = decodeRecord(record, proof, start, seq)
	}
	return o, err
}

// Choose a literal trigram, then recheck the complete pattern. A short query
// or a wildcard boundary must never exclude a valid match.
func trigram(pattern string) string {
	var longest string
	for _, part := range strings.FieldsFunc(pattern, func(r rune) bool { return r == '*' || r == '?' }) {
		if len([]rune(part)) > len([]rune(longest)) {
			longest = part
		}
	}
	chars := []rune(longest)
	if len(chars) < 3 {
		return ""
	}
	return string(chars[:3])
}

func (f Filter) query(limit, offset int) (string, []any) {
	where := " WHERE 1"
	from := "entries e JOIN versions v USING(library,path,start)"
	seq, order := "s.seq", " ORDER BY e.id"
	var args []any
	add := func(condition string, arg any) { where += " AND " + condition; args = append(args, arg) }
	if f.Library != "" {
		add("e.library=?", f.Library)
	}
	if f.Snapshot != "" {
		add("s.id=?", f.Snapshot)
	} else if !f.History {
		where += " AND v.stop IS NULL AND s.seq=(SELECT max(seq) FROM snapshots WHERE library=e.library)"
	}
	if f.Directory != "" {
		add("e.path>=?", []byte(f.Directory+"/"))
		add("e.path<?", []byte(f.Directory+"0"))
	}
	if f.Name != "" {
		name := strings.ToLower(f.Name)
		if gram := trigram(name); gram != "" && f.Digest == "" {
			// Stream the gram's ordered posting list first. With a library filter,
			// SQLite otherwise probes every candidate once per version in the library.
			from = "trigrams t CROSS JOIN entries e ON e.id=t.entry CROSS JOIN versions v USING(library,path,start)"
			order = " ORDER BY t.entry"
			add("t.gram=?", gram)
		}
		if strings.ContainsAny(name, "*?") {
			add("e.name GLOB ?", strings.ReplaceAll(name, "[", "[[]"))
		} else {
			add("instr(e.name,?)>0", name)
		}
	}
	if f.Path != "" {
		add("instr(e.path,?)>0", []byte(f.Path))
	}
	if f.Extension != "" {
		add("e.extension=?", "."+strings.ToLower(strings.TrimPrefix(f.Extension, ".")))
	}
	for _, v := range []struct {
		expr  string
		value *int64
	}{
		{"e.size>=?", f.MinSize}, {"e.size<=?", f.MaxSize}, {"e.modified>=?", f.From}, {"e.modified<?", f.Until},
	} {
		if v.value != nil {
			add(v.expr, *v.value)
		}
	}
	join := " LEFT JOIN "
	if f.Digest != "" {
		join = " JOIN "
		algo := "blake3"
		if len(f.Digest) == 32 {
			algo = "md5"
		}
		add("json_extract(p.proof,'$."+algo+"')=?", strings.ToLower(f.Digest))
	}

	if f.History {
		// SQLite reads bare columns from the row that supplied the sole max().
		// A path has at most one observation at any given snapshot sequence.
		seq, order = "max(s.seq)", " GROUP BY e.library,e.path ORDER BY e.library,e.path"
	}
	query := "SELECT " + seq + "," + observationFields + `
 FROM ` + from + `
 JOIN libraries l ON l.id=e.library
 JOIN snapshots s ON s.library=e.library AND e.start<=s.seq AND (v.stop IS NULL OR v.stop>s.seq)` +
		join + proofJoin + where + order + " LIMIT ? OFFSET ?"
	return query, append(args, limit, offset)
}

func (s *Store) Search(ctx context.Context, f Filter, limit, offset int) ([]Observation, error) {
	query, args := f.query(limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Observation{}
	for rows.Next() {
		o, err := readObservation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, o)
	}
	return items, rows.Err()
}
