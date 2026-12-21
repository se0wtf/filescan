package hide

import "testing"

func TestRules(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          bool
	}{
		{"Documents/*", "Documents/a/b", true},
		{"Documents/*", "documents/a", false},
		{"Documents/*", "Other/Documents/a", false},
		{"Documents/*", "Documents-old/a", false},
		{"**/Documents/*", "Documents/a", true},
		{"**/Documents/*", "A/B/Documents/a", true},
		{"*.tmp", "a/b.tmp", true},
		{"*.tmp", "a.tmp/b", false},
		{"A/*/x", "A/b/c/x", false},
		{"A/*/x", "A/b/x", true},
	} {
		r, err := compile(Rule{Pattern: tc.pattern})
		if err != nil || r.MatchString(tc.path) != tc.want {
			t.Error(tc, err)
		}
	}
	r, _ := compile(Rule{Folder: "A*"})
	if !r.MatchString("A*/b") || r.MatchString("ABC/b") {
		t.Error("literal folder")
	}
	for _, bad := range []string{"", "../a", "a//b", "/a", "a/./b", "a/"} {
		if _, err := compile(Rule{Pattern: bad}); err == nil {
			t.Error(bad)
		}
	}
}
