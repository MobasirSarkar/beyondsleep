package secrets_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestSecretsAreFoundByLine(t *testing.T) {
	join := strings.Join
	samples := map[string]string{
		"private key":       join([]string{"-----BEGIN ", "RSA PRIVATE KEY-----"}, ""),
		"AWS access key":    join([]string{"AKIA", "Z7QK3MDLPWX2N4RT"}, ""),
		"GitHub token":      join([]string{"ghp", "_", strings.Repeat("aB3", 12)}, ""),
		"Slack token":       join([]string{"xox", "b-", "1234567890-abcdefghij"}, ""),
		"Stripe live key":   join([]string{"sk", "_live_", strings.Repeat("Ab1", 8)}, ""),
		"Google API key":    join([]string{"AI", "za", strings.Repeat("Bc2_d", 7)}, ""),
		"API secret key":    join([]string{"sk", "-ant-", strings.Repeat("Q9w", 12)}, ""),
		"JSON web token":    join([]string{"ey", "JhbGciOiJIUzI1NiJ9.ey", "JzdWIiOiIxMjM0In0.", "dozjgNryP4J3jVmNHl0w5N"}, ""),
		"password in a URL": join([]string{"postgres://app:", "hunter2", "@db.internal:5432/app"}, ""),
	}
	for rule, sample := range samples {
		err := secrets.Check("| id | value |\n|---|---|\n| 1 | " + sample + " |\n")
		found, isFound := errors.AsType[*secrets.Found](err)
		if !isFound || len(found.Findings) == 0 || found.Findings[0].Rule != rule || found.Findings[0].Line != 3 {
			t.Errorf("%s: %v", rule, err)
			continue
		}
		if strings.Contains(err.Error(), sample) {
			t.Errorf("%s: the error must not repeat the secret", rule)
		}
	}
}

func TestPlainReportsPass(t *testing.T) {
	text := "---\nkind: night\n---\n| Mission | PR |\n|---|---|\n| daily-digest | https://github.com/example/api/pull/42 |\n| 019b0a00-0000-7000-8000-000000000001 | sk-short | AKIA lower akiaz7qk3mdlpwx2n4rt |\nhttps://user@example.com/path\nask-ant-colony\n"
	if err := secrets.Check(text); err != nil {
		t.Fatalf("false positive: %v", err)
	}
}
