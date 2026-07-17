package vpngate

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

type openvpnRunner struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	cancel context.CancelFunc
	nodeID string
	pid    int
}

func (r *openvpnRunner) running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cmd != nil && r.cmd.Process != nil && r.cmd.ProcessState == nil
}

func (r *openvpnRunner) pidValue() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pid
}

func (r *openvpnRunner) stop() {
	r.mu.Lock()
	cmd := r.cmd
	cancel := r.cancel
	r.cmd = nil
	r.cancel = nil
	r.nodeID = ""
	r.pid = 0
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
	_ = cleanupPolicyRouting()
}

func (r *openvpnRunner) start(ctx context.Context, node model.VpngateNode, keepAlive bool) error {
	if !tunSupported() {
		return errors.New("VPNGate OpenVPN gateway is only supported on Linux hosts with TUN/TAP")
	}
	if _, err := exec.LookPath(openvpnPath()); err != nil {
		return errors.New("openvpn command not found; install openvpn first")
	}
	if err := ensureFiles(node); err != nil {
		return err
	}
	r.stop()
	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, openvpnPath(), openvpnArgs(node, keepAlive)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	r.mu.Lock()
	r.cmd = cmd
	r.cancel = cancel
	r.nodeID = node.NodeID
	r.pid = cmd.Process.Pid
	r.mu.Unlock()
	addLog("INFO", "OpenVPN", "started OpenVPN for node "+node.NodeID)

	ready := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		started := time.Now()
		for scanner.Scan() {
			line := scanner.Text()
			lower := strings.ToLower(line)
			level := "INFO"
			if strings.Contains(lower, "error") || strings.Contains(lower, "failed") || strings.Contains(lower, "fatal") || strings.Contains(lower, "cannot") {
				level = "ERROR"
			} else if strings.Contains(lower, "warn") {
				level = "WARNING"
			}
			addLog(level, "OpenVPN", line)
			if strings.Contains(lower, "initialization sequence completed") {
				select {
				case ready <- nil:
				default:
				}
			}
			if time.Since(started) > 45*time.Second {
				select {
				case ready <- errors.New("openvpn initialization timed out"):
				default:
				}
			}
		}
		if err := scanner.Err(); err != nil {
			addLog("WARNING", "OpenVPN", err.Error())
		}
		select {
		case ready <- errors.New("openvpn exited before initialization"):
		default:
		}
	}()

	select {
	case err := <-ready:
		if err != nil {
			r.stop()
			return err
		}
	case <-time.After(45 * time.Second):
		r.stop()
		return errors.New("openvpn initialization timed out")
	case <-ctx.Done():
		r.stop()
		return ctx.Err()
	}
	if err := setupPolicyRouting(); err != nil {
		addLog("WARNING", "Routing", err.Error())
	}
	return nil
}

func openvpnPath() string {
	if v := os.Getenv("XUI_VPNGATE_OPENVPN"); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return "openvpn"
}

func ensureFiles(node model.VpngateNode) error {
	if err := os.MkdirAll(configsDir(), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(authFile(), []byte("vpn\nvpn\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(configPath(node.NodeID), []byte(node.ConfigText), 0o600)
}

func configPath(nodeID string) string {
	return filepath.Join(configsDir(), sanitizeID(nodeID)+".ovpn")
}

func openvpnArgs(node model.VpngateNode, keepAlive bool) []string {
	args := []string{
		"--config", configPath(node.NodeID),
		"--dev", "tun0",
		"--dev-type", "tun",
		"--pull-filter", "ignore", "route-ipv6",
		"--pull-filter", "ignore", "ifconfig-ipv6",
		"--route-delay", "2",
		"--connect-retry-max", "1",
		"--connect-timeout", "15",
		"--auth-user-pass", authFile(),
		"--auth-nocache",
		"--verb", "3",
		"--data-ciphers", "AES-128-CBC:AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305",
	}
	if _, err := os.Stat("/etc/ssl/certs"); err == nil {
		args = append(args, "--capath", "/etc/ssl/certs")
	}
	if !keepAlive {
		args = append(args, "--route-nopull")
	}
	return args
}

func healthCheckViaProxy(cfg Config) ExitIPResult {
	start := time.Now()
	client := &httpClientViaProxy{proxy: proxyURL(cfg)}
	ip, err := client.get(context.Background(), "https://api.ipify.org", 8*time.Second)
	if err != nil || strings.TrimSpace(ip) == "" {
		ip, err = client.get(context.Background(), "http://api.ipify.org", 8*time.Second)
	}
	if err != nil {
		return ExitIPResult{OK: false, Error: err.Error()}
	}
	return ExitIPResult{OK: true, IP: strings.TrimSpace(ip), LatencyMs: int(time.Since(start).Milliseconds())}
}

func setupPolicyRouting() error {
	if !tunSupported() {
		return nil
	}
	if out, err := exec.Command("ip", "route", "replace", "default", "dev", "tun0", "table", "100").CombinedOutput(); err != nil {
		return fmt.Errorf("configure route table 100: %s", strings.TrimSpace(string(out)))
	}
	_ = exec.Command("ip", "rule", "del", "oif", "tun0", "table", "100").Run()
	if out, err := exec.Command("ip", "rule", "add", "oif", "tun0", "table", "100").CombinedOutput(); err != nil {
		return fmt.Errorf("configure policy rule: %s", strings.TrimSpace(string(out)))
	}
	_ = exec.Command("sysctl", "-w", "net.ipv4.conf.all.rp_filter=2").Run()
	_ = exec.Command("sysctl", "-w", "net.ipv4.conf.default.rp_filter=2").Run()
	_ = exec.Command("sysctl", "-w", "net.ipv4.conf.tun0.rp_filter=2").Run()
	return nil
}

func cleanupPolicyRouting() error {
	if !tunSupported() {
		return nil
	}
	_ = exec.Command("ip", "rule", "del", "oif", "tun0", "table", "100").Run()
	_ = exec.Command("ip", "route", "flush", "table", "100").Run()
	return nil
}
