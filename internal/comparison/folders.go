package comparison

import (
	"context"
	"fmt"
	"unicode/utf8"
)

type folder struct {
	Library      string   `json:"library_id"`
	Path         string   `json:"path"`
	Raw          []byte   `json:"path_bytes,omitempty"`
	Direct       bool     `json:"direct"`
	Total        Amount   `json:"total"`
	Missing      Amount   `json:"missing"`
	Unknown      Amount   `json:"missing_path_unknown"`
	Contents     Amount   `json:"contents"`
	Verified     Amount   `json:"verified"`
	CountPercent *float64 `json:"count_percent"`
	BytePercent  *float64 `json:"byte_percent"`
}

// Roll up one level at a time. The finding filter restricts the visible
// counts, while the folder's coverage still includes its covered contents.
// Byte slicing preserves distinct non-UTF8 directory names.
const folderQuery = `
WITH scoped AS (
 SELECT lib,b,size,missing,missing_path_unknown,verified,kind,(%s) selected,
 CAST(path AS BLOB) raw FROM result WHERE %s
), children AS (
 SELECT *,instr(substr(raw,%d),x'2f') slash FROM scoped
), grouped AS (
 SELECT *,substr(raw,1,%d+max(0,slash-1)) dir,slash=0 direct FROM children
), ranked AS (
 SELECT *,row_number() OVER(PARTITION BY lib,dir,direct,b,size) n FROM grouped
)
SELECT lib,dir,direct,
 count(*) FILTER(WHERE selected) files,coalesce(sum(size) FILTER(WHERE selected),0) bytes,
 count(*) FILTER(WHERE selected AND missing),coalesce(sum(size) FILTER(WHERE selected AND missing),0),
 count(*) FILTER(WHERE selected AND missing_path_unknown),coalesce(sum(size) FILTER(WHERE selected AND missing_path_unknown),0),
 count(*) FILTER(WHERE b!='' AND n=1),coalesce(sum(size) FILTER(WHERE b!='' AND n=1),0),
 count(*) FILTER(WHERE verified AND n=1),coalesce(sum(size) FILTER(WHERE verified AND n=1),0)
 FROM ranked GROUP BY lib,dir,direct HAVING files>0 ORDER BY %s LIMIT ? OFFSET ?`

func (j *job) folders(ctx context.Context, s selection, w window, p page) (page, error) {
	order := "dir,lib,direct"
	if s.order == "size DESC,path,lib,id" {
		order = "bytes DESC,dir,lib,direct"
	}
	if s.order == "lib,path,id" {
		order = "lib,dir,direct"
	}
	query := fmt.Sprintf(folderQuery, s.filter, s.scope, len(s.prefix)+1, len(s.prefix), order)
	rows, err := j.db.QueryContext(ctx, query, append(s.args, w.limit+1, w.offset)...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	items := []folder{}
	for rows.Next() {
		if len(items) == w.limit {
			p.Next = w.cursor(w.offset + w.limit)
			break
		}
		var f folder
		var raw []byte
		if err = rows.Scan(&f.Library, &raw, &f.Direct, &f.Total.Count, &f.Total.Bytes, &f.Missing.Count, &f.Missing.Bytes, &f.Unknown.Count, &f.Unknown.Bytes, &f.Contents.Count, &f.Contents.Bytes, &f.Verified.Count, &f.Verified.Bytes); err != nil {
			return p, err
		}
		if f.Direct && len(raw) > 0 {
			raw = raw[:len(raw)-1]
		}
		if s.extra {
			f.Missing = Amount{}
			f.Unknown = Amount{}
		}
		f.Path = string(raw)
		if !utf8.Valid(raw) {
			f.Raw = raw
		}
		f.CountPercent = ratio(f.Verified.Count, f.Contents.Count)
		f.BytePercent = ratio(f.Verified.Bytes, f.Contents.Bytes)
		items = append(items, f)
	}
	p.Items = items
	return p, rows.Err()
}
