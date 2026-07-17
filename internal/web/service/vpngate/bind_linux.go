//go:build linux

package vpngate

import (
	"net"
	"syscall"
	"time"
)

func tunSupported() bool { return true }

func dialViaTun(network, address string, timeout time.Duration) (net.Conn, error) {
	d := net.Dialer{
		Timeout: timeout,
		Control: func(_, _ string, c syscall.RawConn) error {
			var serr error
			err := c.Control(func(fd uintptr) {
				serr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, "tun0")
			})
			if err != nil {
				return err
			}
			return serr
		},
	}
	return d.Dial(network, address)
}
