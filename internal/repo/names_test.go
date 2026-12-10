package repo_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

func TestParseBranch(t *testing.T) {
	for _, raw := range []string{"main", "feat-x", "release/1.2", "beyond/daily-digest"} {
		if _, err := repo.ParseBranch(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "-f", "--force", "/main", ".hidden", "a..b", "a//b", "a/", "a.", "a.lock", "a/.b", "a@{1}", "a b", "a;rm", "a$(x)", "a\nb"} {
		if _, err := repo.ParseBranch(raw); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}

func TestParseFullName(t *testing.T) {
	for _, raw := range []string{"your-org/api", "Owner/repo.name_1"} {
		if _, err := repo.ParseFullName(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "api", "a/b/c", "-o/r", "o/-r", "o/..", "o/.", "o r/x", "o/r;x"} {
		if _, err := repo.ParseFullName(raw); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}

func TestParseName(t *testing.T) {
	if _, err := repo.ParseName("api"); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "-api", "API", "a/b"} {
		if _, err := repo.ParseName(raw); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}
