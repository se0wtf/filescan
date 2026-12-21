package comparison

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/se0wtf/filescan/internal/hide"
	"github.com/se0wtf/filescan/internal/scanner"
)

type file struct {
	ID      int64  `json:"id"`
	Library string `json:"library_id"`
	Scan    string `json:"snapshot_id"`
	scanner.Record
	Findings []string `json:"findings,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
}
type page struct {
	Hidden int64  `json:"hidden,omitempty"`
	Total  Amount `json:"total"`
	Next   string `json:"next,omitempty"`
	Items  any    `json:"items"`
}

// Keep each displayed finding and its selection predicate together. Only
// these fixed expressions enter the query. User-supplied values are bound.
var filters = map[string]string{
	"":                     "missing OR missing_path_unknown",
	"extra":                "missing",
	"all":                  "kind='entry'",
	"error":                "kind='error'",
	"excluded":             "kind='excluded'",
	"copy_short":           "copy_short",
	"exact_short":          "exact_short",
	"copy_unknown":         "copy_unknown",
	"exact_unknown":        "exact_unknown",
	"exact":                "exact",
	"relocated":            "verified AND NOT exact",
	"modified":             "modified",
	"duplicate":            "duplicate",
	"missing":              "missing",
	"missing_path_unknown": "missing_path_unknown",
	"unverified":           "unverified",
	"checksum":             "checksum AND NOT verified",
	"probable":             "probable AND NOT (verified OR checksum)",
	"ambiguous":            "probable>1 AND NOT (verified OR checksum)",
}

func (s selection) labels() string {
	if s.extra {
		return "'extra'"
	}
	names := []string{"missing", "missing_path_unknown", "modified", "exact", "relocated", "duplicate",
		"copy_short", "copy_unknown", "exact_short", "exact_unknown", "unverified", "checksum", "error", "excluded"}
	if s.show {
		names = append(names, "probable", "ambiguous")
	}
	expressions := make([]string, 0, len(names))
	for _, name := range names {
		expressions = append(expressions, "CASE WHEN "+filters[name]+" THEN '"+name+" ' ELSE '' END")
	}
	return strings.Join(expressions, " || ")
}

func (j *job) results(r *http.Request, side int, mode string, w window) (page, error) {
	var p page
	s, err := selectRows(r.URL.Query(), side, mode)
	if err != nil {
		return p, err
	}
	filter, err := hide.Parse(r.URL.Query().Get("hide"))
	if err != nil {
		return p, badQuery
	}
	defer filter.Close()
	if filter != 0 {
		s.scope += " AND path_visible(?,lib,path)"
		s.args = append(s.args, int64(filter))
	}
	ctx := r.Context()
	where := s.scope + " AND (" + s.filter + ")"
	// Only these predicates are fully represented in the review index.
	// Folder coverage needs the complete population, including verified files.
	table := "result"
	if !s.folders {
		switch s.filter {
		case filters[""], filters["missing"], filters["missing_path_unknown"], filters["modified"]:
			table = "review"
		}
	}
	if err := j.db.QueryRowContext(ctx, "SELECT count(*),coalesce(sum(size),0) FROM "+table+" WHERE "+where, s.args...).Scan(&p.Total.Count, &p.Total.Bytes); err != nil {
		return p, err
	}
	if s.folders {
		return j.folders(ctx, s, w, p)
	}
	items := []file{}
	// Hydrate full records and labels only for the requested page. Repeat
	// the order outside the subquery because IN discards ordering.
	windowSQL := where + " ORDER BY " + s.order + " LIMIT ? OFFSET ?"
	if table == "review" {
		windowSQL = "id IN (SELECT id FROM review WHERE " + windowSQL + ") ORDER BY " + s.order
	}
	query := "SELECT id,lib,scan,record," + s.labels() + " FROM result WHERE " + windowSQL
	rows, err := j.db.QueryContext(ctx, query, append(s.args, w.limit+1, w.offset)...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(items) == w.limit {
			p.Next = w.cursor(w.offset + w.limit)
			break
		}
		var f file
		var data, labels string
		if err = rows.Scan(&f.ID, &f.Library, &f.Scan, &data, &labels); err != nil {
			return p, err
		}
		if err = json.Unmarshal([]byte(data), &f.Record); err != nil {
			return p, err
		}
		f.Findings = strings.Fields(labels)
		items = append(items, f)
	}
	p.Items = items
	return p, rows.Err()
}

const candidateSQL = `
WITH possible AS (
 SELECT t.id FROM entry s JOIN entry t INDEXED BY by_path ON t.side=1-s.side AND t.match_path=s.match_path WHERE s.id=?1
 UNION SELECT t.id FROM entry s JOIN entry t INDEXED BY by_norm_path ON t.side=1-s.side AND t.norm_path=s.norm_path AND t.match_path!=s.match_path WHERE s.id=?1
 UNION SELECT t.id FROM entry s JOIN entry t INDEXED BY by_content ON t.side=1-s.side AND t.b=s.b AND t.size=s.size WHERE s.id=?1 AND s.b!=''
 UNION SELECT t.id FROM entry s JOIN entry t INDEXED BY by_md ON t.side=1-s.side AND t.md=s.md AND t.size=s.size WHERE s.id=?1 AND s.md!=''
 UNION SELECT t.id FROM entry s JOIN entry t INDEXED BY by_norm_name ON t.side=1-s.side AND t.norm_name=s.norm_name AND t.size=s.size WHERE s.id=?1 AND ?2
), candidates AS (SELECT t.id,t.lib,t.scan,t.size,t.path, CASE
 WHEN (s.match_path=t.match_path OR s.norm_path=t.norm_path) AND ` + conflict + ` THEN 'modified'
 WHEN s.size=t.size AND s.b!='' AND s.b=t.b THEN 'blake3'
 WHEN ` + checksum + ` THEN 'md5_size'
 WHEN ` + probable + ` AND ?2 THEN CASE WHEN s.match_path=t.match_path OR s.norm_path=t.norm_path THEN 'path_size' ELSE 'filename_size' END
 END evidence
 FROM possible p JOIN entry t ON t.id=p.id JOIN entry s ON s.id=?1
 WHERE s.kind='entry' AND t.kind='entry')`
const candidatePage = `
 SELECT id,lib,scan,(SELECT record FROM entry WHERE entry.id=candidates.id),evidence,count(*) OVER(),sum(size) OVER() FROM candidates WHERE evidence IS NOT NULL`
const candidateOrder = `
 ORDER BY CASE evidence WHEN 'blake3' THEN 1 WHEN 'md5_size' THEN 2 WHEN 'path_size' THEN 3 WHEN 'filename_size' THEN 4 ELSE 5 END,id LIMIT ?3 OFFSET ?4`

func (j *job) candidates(r *http.Request, w window) (page, error) {
	var p page
	items := []file{}
	q := r.URL.Query()
	id, err := strconv.ParseInt(q.Get("entry"), 10, 64)
	if err != nil || id < 1 {
		return p, badQuery
	}
	filter, err := hide.Parse(q.Get("hide"))
	if err != nil {
		return p, badQuery
	}
	defer filter.Close()
	args := []any{id, q.Get("probable") != "false", w.limit + 1, w.offset}
	query := candidateSQL + candidatePage
	if filter != 0 {
		// Count separately so a fully hidden page still explains the evidence.
		err = j.db.QueryRowContext(r.Context(), candidateSQL+" SELECT count(*) FROM candidates WHERE evidence IS NOT NULL AND NOT path_visible(?3,lib,path)", id, args[1], int64(filter)).Scan(&p.Hidden)
		if err != nil {
			return p, err
		}
		query += " AND path_visible(?5,lib,path)"
		args = append(args, int64(filter))
	}
	rows, err := j.db.QueryContext(r.Context(), query+candidateOrder, args...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(items) == w.limit {
			p.Next = w.cursor(w.offset + w.limit)
			break
		}
		var f file
		var raw string
		if err = rows.Scan(&f.ID, &f.Library, &f.Scan, &raw, &f.Evidence, &p.Total.Count, &p.Total.Bytes); err != nil {
			return p, err
		}
		if err = json.Unmarshal([]byte(raw), &f.Record); err != nil {
			return p, err
		}
		items = append(items, f)
	}
	p.Items = items
	return p, rows.Err()
}
