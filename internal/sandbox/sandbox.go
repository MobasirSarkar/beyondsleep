//go:build linux

package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

type Namespace struct{ inode uint64 }

type UnavailableError struct{ Err error }

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("sandbox: cannot create a user and PID namespace (%v); on Ubuntu, allow it for beyond with an AppArmor profile, see docs/engineering.md", e.Err)
}

func (e *UnavailableError) Unwrap() error {
	return e.Err
}

const probeBinary = "true"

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

func Self() (Namespace, error) {
	return Of(os.Getpid())
}
