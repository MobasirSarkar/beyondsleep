//go:build unix && !linux

package sandbox

import (
	"context"
	"errors"
	"syscall"
)

var errNeedsLinux = errors.New("players run only on Linux; run beyond serve on a Linux machine or VM")

// Only Linux has the namespaces a player runs in. Everything here refuses, so
// the board and the owner's commands build elsewhere and no player ever runs
// without a sandbox.

func Attr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func PaneAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}

func Check(context.Context) error {
	return &UnavailableError{Err: errNeedsLinux}
}

func Of(int) (Namespace, error) {
	return Namespace{}, &UnavailableError{Err: errNeedsLinux}
}

func Parent(int) (int, error) {
	return 0, &UnavailableError{Err: errNeedsLinux}
}

func Self() (Namespace, error) {
	return Namespace{}, &UnavailableError{Err: errNeedsLinux}
}
