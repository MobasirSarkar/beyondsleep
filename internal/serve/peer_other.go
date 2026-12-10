//go:build !linux

package serve

import (
	"errors"
	"net"
)

func checkPeer(*net.UnixConn) error {
	return errors.New("beyond serve runs on Linux only")
}
