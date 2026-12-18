package catalog

import (
	"path/filepath"
	"strings"
	"testing"
)

// A library restriction used to make SQLite visit every candidate for
// every version. Guard the outer loop, without a machine-specific time limit.
func TestSearchPlans(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "catalog"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, tc := range []struct {
		filter Filter
		first  string
	}{
		{Filter{Name: "book[????].pdf", Library: "123"}, "SEARCH t USING PRIMARY KEY (gram=?)"},
		{Filter{Name: "toto", History: true}, "SEARCH t USING PRIMARY KEY (gram=?)"},
		{Filter{Digest: strings.Repeat("a", 64)}, "SEARCH p USING INDEX blake3_lookup"},
		{Filter{Digest: strings.Repeat("a", 32)}, "SEARCH p USING INDEX md5_lookup"},
	} {
		q, args := tc.filter.query(101, 0)
		var id, parent, unused int
		var detail string
		if err := store.db.QueryRow("EXPLAIN QUERY PLAN "+q, args...).Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(detail, tc.first) {
			t.Errorf("outer loop for %+v = %q, want %q", tc.filter, detail, tc.first)
		}
	}
}
