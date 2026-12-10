package repo_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

func TestParsePRNumber(t *testing.T) {
	accepted, err := repo.ParsePRNumber(42)
	if err != nil || accepted.String() != "42" {
		t.Fatalf("got %v, %v; want 42", accepted, err)
	}
	for _, raw := range []int64{0, -1, 1 << 31} {
		_, err := repo.ParsePRNumber(raw)
		if _, typed := errors.AsType[*repo.ParseError](err); !typed {
			t.Errorf("%d: got %v, want *repo.ParseError", raw, err)
		}
	}
}

func TestParseCommitSHA(t *testing.T) {
	valid := strings.Repeat("a1", 20)
	accepted, err := repo.ParseCommitSHA(valid)
	if err != nil || accepted.String() != valid {
		t.Fatalf("got %v, %v; want %s", accepted, err, valid)
	}
	rejected := map[string]string{
		"short":      "abc123",
		"uppercase":  strings.Repeat("A1", 20),
		"flag":       "-" + strings.Repeat("a", 39),
		"non hex":    strings.Repeat("g", 40),
		"multi byte": strings.Repeat("é", 20),
	}
	for name, raw := range rejected {
		t.Run(name, func(t *testing.T) {
			_, err := repo.ParseCommitSHA(raw)
			if _, typed := errors.AsType[*repo.ParseError](err); !typed {
				t.Fatalf("got %v, want *repo.ParseError", err)
			}
		})
	}
}

func FuzzParseCommitSHA(f *testing.F) {
	f.Add(strings.Repeat("0", 40))
	f.Add("--upload-pack=evil")
	f.Fuzz(func(t *testing.T, raw string) {
		sha, err := repo.ParseCommitSHA(raw)
		if err != nil {
			return
		}
		if strings.HasPrefix(sha.String(), "-") || len(sha.String()) != 40 {
			t.Fatalf("accepted unsafe value %q", raw)
		}
	})
}
