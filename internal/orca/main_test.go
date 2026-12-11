package orca_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

var fakeOrca string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakeorca")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeOrca = filepath.Join(dir, "orca")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", fakeOrca, "../../testdata/fakeorca")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build fakeorca:", err)
		os.Exit(1)
	}
	code := leakcheck.Main(m)
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
