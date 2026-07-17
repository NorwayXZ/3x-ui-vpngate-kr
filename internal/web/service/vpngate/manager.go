package vpngate

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

type Service struct{}

var manager = &gatewayManager{}

type gatewayManager struct {
	mu      sync.Mutex
	runner  openvpnRunner
	proxy   proxyServer
	running bool
}

func (s *Service) Status() (Status, error) {
	return manager.status()
}

func (s *Service) SaveConfig(req SaveConfigRequest) (Config, error) {
	setting, err := getSettingModel(nil)
	if err != nil {
		return Config{}, err
	}
	next := setting
	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.Mode != "" {
		next.Mode = req.Mode
	}
	if req.Country != "" || next.Mode != "fixed_country" {
		next.Country = req.Country
	}
	if lock := countryLock(); lock != "" {
		next.Country = lock
	}
	if req.FixedNodeID != "" || next.Mode != "fixed_node" {
		next.FixedNodeID = req.FixedNodeID
	}
	if req.OutboundTag != "" {
		next.OutboundTag = req.OutboundTag
	}
	if req.ProxyHost != "" {
		next.ProxyHost = req.ProxyHost
	}
	if req.ProxyPort != 0 {
		next.ProxyPort = req.ProxyPort
	}
	if req.RefreshInterval != 0 {
		next.RefreshInterval = req.RefreshInterval
	}
	if req.ProbeInterval != 0 {
		next.ProbeInterval = req.ProbeInterval
	}
	if req.FailoverPolicy != "" {
		next.FailoverPolicy = req.FailoverPolicy
	}
	if req.MaxProbeConcurrency != 0 {
		next.MaxProbeConcurrency = req.MaxProbeConcurrency
	}
	if req.MaxScanRows != 0 {
		next.MaxScanRows = req.MaxScanRows
	}
	next, err = saveSettingModel(next)
	if err != nil {
		return Config{}, err
	}
	cfg := configFromModel(next)
	if !cfg.Enabled {
		manager.stop(false)
	}
	return cfg, nil
}

func (s *Service) Nodes() ([]Node, error) {
	rows, err := listNodeModels()
	if err != nil {
		return nil, err
	}
	out := make([]Node, 0, len(rows))
	for _, row := range rows {
		out = append(out, nodeFromModel(row, false))
	}
	return out, nil
}

func (s *Service) Refresh(ctx context.Context) ([]Node, error) {
	setting, err := getSettingModel(nil)
	if err != nil {
		return nil, err
	}
	cfg := configFromModel(setting)
	addLog("INFO", "Fetcher", "refreshing VPNGate node list")
	nodes, err := fetchCandidates(ctx, cfg.MaxScanRows)
	if err != nil {
		addLog("ERROR", "Fetcher", err.Error())
		_ = setRuntime(map[string]any{"last_error": err.Error(), "last_message": "fetch failed"})
		return nil, err
	}
	if err := upsertNodes(nodes); err != nil {
		return nil, err
	}
	pruneCountryLockedNodes()
	now := nowSec()
	_ = database.GetDB().Model(&model.VpngateSetting{}).Where("id = 1").Update("last_fetch_at", now).Error
	if lock := countryLock(); lock != "" {
		addLog("INFO", "Fetcher", fmt.Sprintf("fetched %d VPNGate %s nodes", len(nodes), lock))
	} else {
		addLog("INFO", "Fetcher", fmt.Sprintf("fetched %d VPNGate nodes", len(nodes)))
	}
	return (&Service{}).Nodes()
}

func (s *Service) Probe(ctx context.Context, req ProbeRequest) ([]Node, error) {
	setting, err := getSettingModel(nil)
	if err != nil {
		return nil, err
	}
	cfg := configFromModel(setting)
	nodes, err := probeNodes(ctx, req.NodeIDs, req.Limit, cfg.MaxProbeConcurrency)
	if err != nil {
		return nil, err
	}
	now := nowSec()
	_ = database.GetDB().Model(&model.VpngateSetting{}).Where("id = 1").Update("last_probe_at", now).Error
	addLog("INFO", "Probe", fmt.Sprintf("probed %d VPNGate nodes", len(nodes)))
	return nodes, nil
}

func (s *Service) Start(ctx context.Context) error {
	setting, err := getSettingModel(nil)
	if err != nil {
		return err
	}
	setting.Enabled = true
	if setting, err = saveSettingModel(setting); err != nil {
		return err
	}
	return manager.start(ctx, configFromModel(setting))
}

func (s *Service) Stop() error {
	setting, err := getSettingModel(nil)
	if err != nil {
		return err
	}
	setting.Enabled = false
	if _, err := saveSettingModel(setting); err != nil {
		return err
	}
	manager.stop(true)
	return nil
}

func (s *Service) Restart(ctx context.Context) error {
	manager.stop(false)
	return s.Start(ctx)
}

func (s *Service) ExitIP(ctx context.Context) (ExitIPResult, error) {
	setting, err := getSettingModel(nil)
	if err != nil {
		return ExitIPResult{}, err
	}
	cfg := configFromModel(setting)
	if !checkProxyPort(cfg.ProxyHost, cfg.ProxyPort) {
		return ExitIPResult{OK: false, Error: "local VPNGate proxy is not listening"}, nil
	}
	ch := make(chan ExitIPResult, 1)
	go func() { ch <- healthCheckViaProxy(cfg) }()
	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		return ExitIPResult{}, ctx.Err()
	case <-time.After(12 * time.Second):
		return ExitIPResult{OK: false, Error: "exit IP check timed out"}, nil
	}
}

func (s *Service) Logs(limit int) ([]LogEntry, error) {
	return readLogs(limit)
}

func (s *Service) Tick(ctx context.Context) {
	setting, err := getSettingModel(nil)
	if err != nil || !setting.Enabled {
		return
	}
	cfg := configFromModel(setting)
	now := nowSec()
	if setting.LastFetchAt == 0 || now-setting.LastFetchAt >= int64(cfg.RefreshInterval*60) {
		_, _ = s.Refresh(ctx)
	}
	if setting.LastProbeAt == 0 || now-setting.LastProbeAt >= int64(cfg.ProbeInterval*60) {
		_, _ = s.Probe(ctx, ProbeRequest{Limit: 20})
	}
	status, _ := manager.status()
	if !status.Running {
		if err := manager.start(ctx, cfg); err != nil {
			addLog("ERROR", "Manager", err.Error())
		}
		return
	}
	res, _ := s.ExitIP(ctx)
	if !res.OK {
		_ = setRuntime(map[string]any{"proxy_ok": false, "last_error": res.Error, "last_health_at": now})
		if cfg.FailoverPolicy == "auto_switch" {
			addLog("WARNING", "Manager", "health check failed, switching node: "+res.Error)
			manager.stop(false)
			if err := manager.start(ctx, cfg); err != nil {
				addLog("ERROR", "Manager", err.Error())
			}
		}
		return
	}
	_ = setRuntime(map[string]any{"proxy_ok": true, "exit_ip": res.IP, "latency_ms": res.LatencyMs, "last_health_at": now, "last_error": ""})
}

func (m *gatewayManager) status() (Status, error) {
	setting, err := getSettingModel(nil)
	if err != nil {
		return Status{}, err
	}
	cfg := configFromModel(setting)
	rt := getRuntime()
	running := m.runner.running()
	return Status{
		Edition:        CurrentEdition(),
		Config:         cfg,
		State:          rt.State,
		Running:        running,
		ProxyOK:        rt.ProxyOK,
		ProxyListening: m.proxy.running() || checkProxyPort(cfg.ProxyHost, cfg.ProxyPort),
		ExitIP:         rt.ExitIP,
		LatencyMs:      rt.LatencyMs,
		ActiveNodeID:   rt.ActiveNodeID,
		LastError:      rt.LastError,
		LastMessage:    rt.LastMessage,
		LastFetchAt:    setting.LastFetchAt,
		LastProbeAt:    setting.LastProbeAt,
		LastSwitchAt:   setting.LastSwitchAt,
		OpenVPNPID:     m.runner.pidValue(),
		DataDir:        dataDir(),
		OpenVPNPath:    openvpnPath(),
		TunSupported:   tunSupported(),
		Outbound:       OutboundFromConfig(cfg),
	}, nil
}

func (m *gatewayManager) start(ctx context.Context, cfg Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !cfg.Enabled {
		return errors.New("VPNGate gateway is disabled")
	}
	if !tunSupported() {
		return errors.New("VPNGate gateway requires Linux with TUN/TAP support")
	}
	if _, err := exec.LookPath(openvpnPath()); err != nil {
		return errors.New("openvpn is not installed")
	}
	node, err := selectNode(cfg)
	if err != nil {
		return err
	}
	now := nowSec()
	_ = setRuntime(map[string]any{
		"state":          "starting",
		"active_node_id": node.NodeID,
		"last_message":   "starting OpenVPN",
		"last_error":     "",
	})
	if err := m.proxy.start(cfg.ProxyHost, cfg.ProxyPort); err != nil {
		_ = setRuntime(map[string]any{"state": "error", "last_error": err.Error(), "proxy_listening": false})
		return err
	}
	if err := m.runner.start(ctx, node, true); err != nil {
		_ = setRuntime(map[string]any{"state": "error", "last_error": err.Error()})
		return err
	}
	_ = database.GetDB().Model(&model.VpngateNode{}).Where("active = ?", true).Update("active", false).Error
	_ = database.GetDB().Model(&model.VpngateNode{}).Where("node_id = ?", node.NodeID).Updates(map[string]any{"active": true, "status": "active"}).Error
	_ = database.GetDB().Model(&model.VpngateSetting{}).Where("id = 1").Updates(map[string]any{
		"last_switch_at":       now,
		"last_success_node_id": node.NodeID,
	}).Error
	_ = setRuntime(map[string]any{
		"state":           "running",
		"active_node_id":  node.NodeID,
		"last_message":    "VPNGate node connected",
		"last_started_at": now,
		"openvpn_pid":     m.runner.pidValue(),
		"proxy_listening": true,
		"last_error":      "",
	})
	addLog("INFO", "Manager", "connected VPNGate node "+node.NodeID)
	return nil
}

func (m *gatewayManager) stop(disabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runner.stop()
	m.proxy.stop()
	now := nowSec()
	_ = database.GetDB().Model(&model.VpngateNode{}).Where("active = ?", true).Updates(map[string]any{"active": false, "status": "available"}).Error
	msg := "VPNGate gateway stopped"
	if disabled {
		msg = "VPNGate gateway disabled"
	}
	_ = setRuntime(map[string]any{
		"state":           "stopped",
		"active_node_id":  "",
		"proxy_ok":        false,
		"proxy_listening": false,
		"last_stopped_at": now,
		"openvpn_pid":     0,
		"last_message":    msg,
		"last_error":      "",
		"last_health_at":  now,
		"latency_ms":      0,
		"exit_ip":         "",
	})
	addLog("INFO", "Manager", msg)
}

func selectNode(cfg Config) (model.VpngateNode, error) {
	if cfg.Mode == "fixed_node" {
		node, err := getNodeModel(cfg.FixedNodeID)
		if err != nil {
			return node, err
		}
		if lock := countryLock(); lock != "" && !countryMatchesLock(node.CountryShort, node.Country, lock) {
			return model.VpngateNode{}, errors.New("fixed VPNGate node is outside this edition country lock")
		}
		return node, nil
	}
	var nodes []model.VpngateNode
	q := applyCountryLockQuery(database.GetDB()).Where("status IN ?", []string{"available", "not_checked", "active"})
	if cfg.Mode == "fixed_country" && cfg.Country != "" {
		q = q.Where("country_short = ? OR UPPER(country) = ?", strings.ToUpper(cfg.Country), strings.ToUpper(cfg.Country))
	}
	if err := q.Find(&nodes).Error; err != nil {
		return model.VpngateNode{}, err
	}
	if len(nodes) == 0 {
		return model.VpngateNode{}, errors.New("no VPNGate nodes available; refresh nodes first")
	}
	sortCandidates(nodes)
	return nodes[0], nil
}
