package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/se0wtf/filescan/internal/scanner"
)

// Index metadata versions once, including retained predecessors during upgrade.
// Foreign keys follow late replay and discard both layers on retention/removal.
func indexVersions(ctx context.Context, tx *sql.Tx, lib string, seq int64) error {
	query := "SELECT library,path,start,record FROM versions"
	var args []any
	if lib != "" {
		query += " WHERE library=? AND start=?"
		args = []any{lib, seq}
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	insert, err := tx.PrepareContext(ctx, "INSERT INTO entries(library,path,start,parent,name,extension,size,modified) VALUES(?,?,?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer insert.Close()
	grams, err := tx.PrepareContext(ctx, "INSERT OR IGNORE INTO trigrams SELECT value,? FROM json_each(?)")
	if err != nil {
		return err
	}
	defer grams.Close()
	for rows.Next() {
		var raw []byte
		var record string
		if err = rows.Scan(&lib, &raw, &seq, &record); err != nil {
			return err
		}
		var r scanner.Record
		if err = json.Unmarshal([]byte(record), &r); err != nil {
			return err
		}
		if r.File == nil {
			continue
		}
		parent := raw[:strings.LastIndexByte(string(raw), '/')+1]
		name := strings.ToLower(r.File.Name)
		result, err := insert.ExecContext(ctx, lib, raw, seq, parent, name, strings.ToLower(r.File.Extension), r.File.Size, r.File.Modified.Unix())
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		chars := []rune(name)
		if len(chars) < 3 {
			continue
		}
		parts := make([]string, len(chars)-2)
		for i := range parts {
			parts[i] = string(chars[i : i+3])
		}
		encoded, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		if _, err = grams.ExecContext(ctx, id, string(encoded)); err != nil {
			return err
		}
	}
	return rows.Err()
}
