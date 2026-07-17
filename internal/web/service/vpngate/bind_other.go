//go:build !linux

package vpngate

import (
	"net"
	"time"
)

func tunSupported() bool { return false }

func dialViaTun(network, address string, timeout time.Duration) (net.Conn, error) {
	d := net.Dialer{Timeout: timeout}
	return d.Dial(network, address)
}
