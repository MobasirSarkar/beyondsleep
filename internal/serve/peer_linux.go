//go:build linux

package serve

import (
	"errors"
	"net"
	"os"
	"syscall"

	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func (ownerCaller) isCaller()  {}
func (playerCaller) isCaller() {}

func identify(conn *net.UnixConn, home sandbox.Namespace) (caller, sandbox.Namespace, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, sandbox.Namespace{}, err
	}
	var credential *syscall.Ucred
	var credentialErr error
	err = raw.Control(func(fd uintptr) {
		credential, credentialErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err := errors.Join(err, credentialErr); err != nil {
		return nil, sandbox.Namespace{}, err
	}
	if int(credential.Uid) != os.Getuid() {
		return nil, sandbox.Namespace{}, errors.New("caller is another user")
	}
	namespace, err := sandbox.Of(int(credential.Pid))
	if err != nil {
		return nil, sandbox.Namespace{}, err
	}
	if namespace == home {
		return ownerCaller{pid: int(credential.Pid), namespace: namespace}, namespace, nil
	}
	return playerCaller{namespace: namespace}, namespace, nil
}
