//go:build unix && !linux

package serve

import (
	"net"

	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func identify(*net.UnixConn, sandbox.Namespace) (caller, sandbox.Namespace, error) {
	namespace, err := sandbox.Self()
	return nil, namespace, err
}
