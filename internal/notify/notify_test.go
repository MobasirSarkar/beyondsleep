package notify_test

import (
	"os"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/notify"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

const helperOutEnv = "NOTIFY_TEST_OUT"

func TestMain(m *testing.M) {
	if out := os.Getenv(helperOutEnv); out != "" {
		if err := os.WriteFile(out, []byte(strings.Join(os.Args[1:], "\n")), 0o600); err != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(leakcheck.Main(m))
}

func TestSendPassesTheChangeAsArguments(t *testing.T) {
	out := t.TempDir() + "/args"
	command, err := config.ParseCommand([]string{os.Args[0], "--coordinator"})
	if err != nil {
		t.Fatal(err)
	}
	notice := notify.Notice{Mission: "phoenix-uniform-code", State: "won", Note: "Won · PR green\x1b]0;title\x07"}
	if err := notify.New(command, []string{helperOutEnv + "=" + out}).Send(t.Context(), notice); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(string(raw), "\n")
	if len(got) != 4 || got[0] != "--coordinator" || got[1] != "phoenix-uniform-code" || got[2] != "won" || strings.ContainsRune(got[3], '\x1b') {
		t.Fatalf("args: %q", got)
	}
}

func TestSendReportsAFailedCommand(t *testing.T) {
	command, err := config.ParseCommand([]string{t.TempDir() + "/missing"})
	if err != nil {
		t.Fatal(err)
	}
	if err := notify.New(command, nil).Send(t.Context(), notify.Notice{}); err == nil {
		t.Fatal("want an error for a missing program")
	}
}
