//go:build linux

package serve

import (
	"errors"
	"net"
	"os"
	"syscall"
)

func checkPeer(conn *net.UnixConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var credential *syscall.Ucred
	var credentialErr error
	err = raw.Control(func(fd uintptr) {
		credential, credentialErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err := errors.Join(err, credentialErr); err != nil {
		return err
	}
	if int(credential.Uid) != os.Getuid() {
		return errors.New("caller is another user")
	}
	return nil
}
