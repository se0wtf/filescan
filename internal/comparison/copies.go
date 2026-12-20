package comparison

import (
	"context"
	"database/sql"
)

// A unit is one physical copy of one digest on one side. Prefer a path
// with an exact candidate when choosing which alias represents that copy.
const units = `
CREATE TABLE member AS SELECT e.id,
 first_value(e.id) OVER (PARTITION BY side,b,size,physical ORDER BY exact DESC,e.id) unit
 FROM entry e JOIN fact USING(id) WHERE e.b!='';
CREATE UNIQUE INDEX members ON member(id);
CREATE TABLE aliases AS SELECT DISTINCT b,size FROM entry JOIN member USING(id) WHERE id!=unit;
CREATE UNIQUE INDEX linked ON aliases(b,size);
CREATE TABLE paired(unit INTEGER PRIMARY KEY,peer INTEGER UNIQUE);
`

// Different contents can never compete for the same copy. Within a digest,
// ordinary paths form independent groups. Only hard links can connect paths.
// Raw path edges always take precedence. A normalized edge is added only
// when no raw path match exists and no snapshot on either side collapses
// distinct raw spellings onto the same key; the side-wide source collision
// check keeps one target unit from satisfying two source units that fall
// into independent path groups.
const edges = `
SELECT s.b,s.size,CASE WHEN a.b IS NULL THEN s.match_path ELSE '' END component,x.unit,y.unit
FROM entry s INDEXED BY by_path JOIN member x ON x.id=s.id
JOIN entry t INDEXED BY by_path ON t.side=1 AND t.match_path=s.match_path AND t.size=s.size AND t.b=s.b
JOIN member y ON y.id=t.id LEFT JOIN aliases a ON a.b=s.b AND a.size=s.size
WHERE s.side=0
UNION ALL
SELECT s.b,s.size,CASE WHEN a.b IS NULL THEN s.match_path ELSE '' END component,x.unit,y.unit
FROM entry s INDEXED BY by_norm_path JOIN member x ON x.id=s.id
JOIN entry t INDEXED BY by_norm_path ON t.side=1 AND t.norm_path=s.norm_path AND t.match_path!=s.match_path AND t.size=s.size AND t.b=s.b
JOIN member y ON y.id=t.id LEFT JOIN aliases a ON a.b=s.b AND a.size=s.size
WHERE s.side=0 AND ` + noRawMatch + ` AND NOT ` + targetCollision + ` AND NOT ` + sideCollision + `
ORDER BY 1,2,3,4,5`

type graph map[int64][]int64

// Find augmenting paths. A greedy assignment can strand a required copy
// when another source unit could use either of two hard-link aliases.
func (g graph) match(order []int64) map[int64]int64 {
	owners := make(map[int64]int64)
	seen := make(map[int64]int64)
	var assign func(int64, int64) bool
	assign = func(src, round int64) bool {
		for _, dst := range g[src] {
			if seen[dst] == round {
				continue
			}
			seen[dst] = round
			if owners[dst] == 0 || assign(owners[dst], round) {
				owners[dst] = src
				return true
			}
		}
		return false
	}
	for _, src := range order {
		assign(src, src)
	}
	return owners
}
func pair(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO paired VALUES(?1,?2),(?2,?1)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	rows, err := tx.QueryContext(ctx, edges)
	if err != nil {
		return err
	}
	defer rows.Close()
	type key struct {
		digest    string
		size      int64
		component string
	}
	var last key
	g := graph{}
	var order []int64
	flush := func() error {
		for dst, src := range g.match(order) {
			if _, err := stmt.ExecContext(ctx, src, dst); err != nil {
				return err
			}
		}
		clear(g)
		order = order[:0]
		return nil
	}
	for rows.Next() {
		var k key
		var src, dst int64
		if err = rows.Scan(&k.digest, &k.size, &k.component, &src, &dst); err != nil {
			return err
		}
		if last != k && len(order) > 0 {
			if err = flush(); err != nil {
				return err
			}
		}
		last = k
		if len(g[src]) == 0 {
			order = append(order, src)
		}
		g[src] = append(g[src], dst)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = flush(); err != nil {
		return err
	}
	return tx.Commit()
}

// Exact assignments consume capacity first. Remaining instances of the
// same digest are interchangeable for copy coverage.
const allocation = `
CREATE TABLE allocation AS
WITH ranked AS (
 SELECT unit,side,b,size,peer IS NOT NULL paired,
 row_number() OVER (PARTITION BY side,b,size ORDER BY peer IS NULL,unit) n
 FROM member JOIN entry USING(id) LEFT JOIN paired USING(unit) WHERE id=unit
), available AS (
 SELECT side,b,size,count(*) capacity FROM ranked GROUP BY side,b,size
)
SELECT r.unit,r.paired,r.n>coalesce(t.capacity,0) short
FROM ranked r LEFT JOIN available t ON t.side=1-r.side AND t.b=r.b AND t.size=r.size;
CREATE UNIQUE INDEX assigned ON allocation(unit);
CREATE VIEW result AS SELECT e.*,m.unit=e.id is_copy,
 m.unit=e.id AND a.short AND NOT (uncertain OR target_error) copy_short,
 m.unit=e.id AND a.short AND (uncertain OR target_error) copy_unknown,
 (NOT exact OR (m.unit=e.id AND NOT a.paired)) AND NOT (path_uncertain OR target_error) exact_short,
 (NOT exact OR (m.unit=e.id AND NOT a.paired)) AND (path_uncertain OR target_error) exact_unknown
 FROM evidence e LEFT JOIN member m USING(id) LEFT JOIN allocation a USING(unit);
`
