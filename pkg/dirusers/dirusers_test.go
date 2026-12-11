package dirusers_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestFindSeesAProcessInTheFolderOrBelow(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "lib")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	pid := start(t, sub, "sleep", "60")
	used, err := dirusers.Proc{}.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, isUsed := used.(dirusers.UsedBy)
	if !isUsed || got.PID != pid || !strings.HasPrefix(got.Command, "sleep 60") {
		t.Fatalf("got %#v, want sleep %d", used, pid)
	}
}

func TestFindIgnoresShellsAndOtherFolders(t *testing.T) {
	dir := t.TempDir()
	start(t, dir, "bash", "-c", "read -r line")
	start(t, t.TempDir(), "sleep", "60")
	used, err := dirusers.Proc{}.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	if used != (dirusers.Unused{}) {
		t.Fatalf("got %#v, want Unused", used)
	}
}

func TestFindNeedsAFolder(t *testing.T) {
	_, err := dirusers.Proc{}.Find(filepath.Join(t.TempDir(), "gone"))
	if _, typed := errors.AsType[*dirusers.ScanError](err); !typed {
		t.Fatalf("got %v, want *dirusers.ScanError", err)
	}
}

func start(t *testing.T, dir, name string, args ...string) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd.Process.Pid
}
