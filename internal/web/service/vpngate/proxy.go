package vpngate

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type proxyServer struct {
	mu     sync.Mutex
	ln     net.Listener
	cancel context.CancelFunc
	addr   string
}

func (p *proxyServer) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ln != nil
}

func (p *proxyServer) start(host string, port int) error {
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if port <= 0 || port > 65535 {
		port = defaultProxyPort
	}
	p.mu.Lock()
	if p.ln != nil {
		p.mu.Unlock()
		return nil
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		p.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.ln = ln
	p.cancel = cancel
	p.addr = ln.Addr().String()
	p.mu.Unlock()

	go p.serve(ctx, ln)
	return nil
}

func (p *proxyServer) stop() {
	p.mu.Lock()
	ln := p.ln
	cancel := p.cancel
	p.ln = nil
	p.cancel = nil
	p.addr = ""
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (p *proxyServer) serve(ctx context.Context, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				time.Sleep(200 * time.Millisecond)
				continue
			}
		}
		go handleProxyConn(conn)
	}
}

func handleProxyConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	br := bufio.NewReader(conn)
	first, err := br.Peek(1)
	if err != nil {
		return
	}
	if first[0] == 0x05 {
		_ = handleSocks5(conn, br)
		return
	}
	_ = handleHTTPProxy(conn, br)
}

func handleSocks5(client net.Conn, br *bufio.Reader) error {
	if _, err := br.ReadByte(); err != nil {
		return err
	}
	nMethods, err := br.ReadByte()
	if err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, br, int64(nMethods)); err != nil {
		return err
	}
	if _, err := client.Write([]byte{0x05, 0x00}); err != nil {
		return err
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(br, head); err != nil {
		return err
	}
	if head[0] != 0x05 || head[1] != 0x01 {
		_, _ = client.Write([]byte{0x05, 0x07, 0, 0x01, 0, 0, 0, 0, 0, 0})
		return errors.New("unsupported socks command")
	}
	host, err := readSocksAddr(br, head[3])
	if err != nil {
		return err
	}
	var portBytes [2]byte
	if _, err := io.ReadFull(br, portBytes[:]); err != nil {
		return err
	}
	port := binary.BigEndian.Uint16(portBytes[:])
	upstream, err := dialViaTun("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))), 20*time.Second)
	if err != nil {
		_, _ = client.Write([]byte{0x05, 0x04, 0, 0x01, 0, 0, 0, 0, 0, 0})
		return err
	}
	defer upstream.Close()
	if _, err := client.Write([]byte{0x05, 0x00, 0, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return err
	}
	relay(client, upstream)
	return nil
}

func readSocksAddr(br *bufio.Reader, atyp byte) (string, error) {
	switch atyp {
	case 0x01:
		b := make([]byte, 4)
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return net.IP(b).String(), nil
	case 0x03:
		l, err := br.ReadByte()
		if err != nil {
			return "", err
		}
		b := make([]byte, int(l))
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return string(b), nil
	case 0x04:
		b := make([]byte, 16)
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return net.IP(b).String(), nil
	default:
		return "", errors.New("unsupported socks address type")
	}
}

func handleHTTPProxy(client net.Conn, br *bufio.Reader) error {
	req, err := http.ReadRequest(br)
	if err != nil {
		return err
	}
	defer req.Body.Close()
	if strings.EqualFold(req.Method, http.MethodConnect) {
		host, port, err := splitHostPortDefault(req.Host, 443)
		if err != nil {
			return err
		}
		upstream, err := dialViaTun("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 20*time.Second)
		if err != nil {
			_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
			return err
		}
		defer upstream.Close()
		if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			return err
		}
		relay(client, upstream)
		return nil
	}
	target := req.URL
	if !target.IsAbs() {
		scheme := "http"
		target = &url.URL{Scheme: scheme, Host: req.Host, Path: req.URL.Path, RawQuery: req.URL.RawQuery}
	}
	host, port, err := splitHostPortDefault(target.Host, defaultPortForScheme(target.Scheme))
	if err != nil {
		return err
	}
	upstream, err := dialViaTun("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 20*time.Second)
	if err != nil {
		_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
		return err
	}
	defer upstream.Close()
	req.RequestURI = ""
	req.URL.Scheme = ""
	req.URL.Host = ""
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Proxy-Connection")
	if err := req.Write(upstream); err != nil {
		return err
	}
	relay(client, upstream)
	return nil
}

func splitHostPortDefault(authority string, def int) (string, int, error) {
	if authority == "" {
		return "", 0, errors.New("empty host")
	}
	host, portText, err := net.SplitHostPort(authority)
	if err == nil {
		port, _ := strconv.Atoi(portText)
		return host, port, nil
	}
	if strings.Contains(err.Error(), "missing port in address") {
		return strings.Trim(authority, "[]"), def, nil
	}
	return "", 0, err
}

func defaultPortForScheme(s string) int {
	if strings.EqualFold(s, "https") {
		return 443
	}
	return 80
}

func relay(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(a, b)
		_ = a.SetDeadline(time.Now())
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(b, a)
		_ = b.SetDeadline(time.Now())
	}()
	wg.Wait()
}

func checkProxyPort(host string, port int) bool {
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 800*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func proxyURL(cfg Config) string {
	host := cfg.ProxyHost
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(host, strconv.Itoa(cfg.ProxyPort)))
}
