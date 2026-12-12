//go:build linux

package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("sandbox: cannot create a user and PID namespace (%v); check that user.max_user_namespaces is above 0", e.Err)
}

func (e *UnavailableError) Unwrap() error {
	return e.Err
}

func Attr() *syscall.SysProcAttr {
	uid, gid := os.Getuid(), os.Getgid()
	return &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWPID,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}},
		Setpgid:     true,
		Pdeathsig:   syscall.SIGKILL,
	}
}

// PaneAttr is Attr for a player that runs in a terminal. A process in its own
// process group is not the terminal's foreground group and cannot read the
// keyboard, so it stays in its parent's group; Pdeathsig still ends it with its parent.
func PaneAttr() *syscall.SysProcAttr {
	attr := Attr()
	attr.Setpgid = false
	return attr
}

func Check(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, probeBinary)
	cmd.Env = []string{}
	cmd.SysProcAttr = Attr()
	if err := cmd.Run(); err != nil {
		return &UnavailableError{Err: err}
	}
	return nil
}

func Of(pid int) (Namespace, error) {
	info, err := os.Stat("/proc/" + strconv.Itoa(pid) + "/ns/pid")
	if err != nil {
		return Namespace{}, fmt.Errorf("sandbox: namespace of %d: %w", pid, err)
	}
	stat, isStat := info.Sys().(*syscall.Stat_t)
	if !isStat {
		return Namespace{}, fmt.Errorf("sandbox: namespace of %d: no inode", pid)
	}
	return Namespace{inode: stat.Ino}, nil
}

// Parent is the process id of pid's parent, as this process's namespace sees it.
func Parent(pid int) (int, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, fmt.Errorf("sandbox: parent of %d: %w", pid, err)
	}
	// The command name in parentheses may hold spaces and ")", so fields count from the last ")".
	end := bytes.LastIndexByte(stat, ')')
	fields := strings.Fields(string(stat[end+1:]))
	if end < 0 || len(fields) < 2 {
		return 0, fmt.Errorf("sandbox: parent of %d: unreadable stat", pid)
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, fmt.Errorf("sandbox: parent of %d: %w", pid, err)
	}
	return parent, nil
}

func Self() (Namespace, error) {
	return Of(os.Getpid())
}
