//go:build linux

package sandbox_test

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

const helperEnv = "SANDBOX_TEST_PARENT"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		runParentHelper()
		return
	}
	os.Exit(leakcheck.Main(m))
}

func runParentHelper() {
	runtime.LockOSThread()
	cmd := exec.CommandContext(context.Background(), "sh", "-c", `cut -d" " -f4 /proc/self/stat; exec sleep 300`)
	cmd.SysProcAttr = sandbox.Attr()
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		os.Exit(3)
	}
	_ = cmd.Wait()
}

func TestChildDiesWhenItsParentIsKilled(t *testing.T) {
	parent := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	parent.Env = []string{"PATH=" + os.Getenv("PATH"), helperEnv + "=1"}
	stdout, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 32)
	n, _ := stdout.Read(line)
	childPID, err := strconv.Atoi(strings.TrimSpace(string(line[:n])))
	if err != nil {
		t.Fatalf("helper printed %q", line[:n])
	}
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(childPID) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child %d outlived its killed parent", childPID)
}

func alive(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && !strings.Contains(string(stat), ") Z ")
}

func TestChildGetsItsOwnNamespace(t *testing.T) {
	if err := sandbox.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "sleep", "5")
	cmd.SysProcAttr = sandbox.Attr()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	self, err := sandbox.Self()
	if err != nil {
		t.Fatal(err)
	}
	child, err := sandbox.Of(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if child == self {
		t.Fatal("child shares the parent namespace")
	}
}

func TestEscapedDaemonDiesWithTheNamespace(t *testing.T) {
	pidFile := t.TempDir() + "/daemon.pid"
	cmd := exec.CommandContext(context.Background(), "sh", "-c",
		"setsid sh -c 'echo $$ > "+pidFile+"; exec sleep 300' </dev/null >/dev/null 2>&1 & sleep 0.3")
	cmd.SysProcAttr = sandbox.Attr()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	insidePID, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if insidePID == 0 {
		t.Fatal("daemon never started")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !anySleep300() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a setsid daemon outlived its namespace")
}

func anySleep300() bool {
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		cmdline, err := os.ReadFile("/proc/" + entry.Name() + "/cmdline")
		if err == nil && string(cmdline) == "sleep\x00300\x00" {
			stat, _ := os.ReadFile("/proc/" + entry.Name() + "/stat")
			if !strings.Contains(string(stat), ") Z ") {
				return true
			}
		}
	}
	return false
}

func TestPaneChildKeepsItsParentsGroupAndGetsItsOwnNamespace(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "5")
	cmd.SysProcAttr = sandbox.PaneAttr()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	group, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if group != syscall.Getpgrp() {
		t.Errorf("group %d, want the parent's %d so the terminal reaches it", group, syscall.Getpgrp())
	}
	self, err := sandbox.Self()
	if err != nil {
		t.Fatal(err)
	}
	child, err := sandbox.Of(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if child == self {
		t.Fatal("child shares the parent namespace")
	}
}

func TestParentIsTheProcessThatStartedIt(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "5")
	cmd.SysProcAttr = sandbox.PaneAttr()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	parent, err := sandbox.Parent(cmd.Process.Pid)
	if err != nil || parent != os.Getpid() {
		t.Fatalf("got %d, %v; want %d", parent, err, os.Getpid())
	}
	if _, err := sandbox.Parent(-1); err == nil {
		t.Error("a missing process has no parent")
	}
}
