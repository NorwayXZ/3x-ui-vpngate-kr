package vpngate

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	apiURL             = "https://www.vpngate.net/api/iphone/"
	defaultOutboundTag = "vpngate-gateway"
	defaultProxyHost   = "127.0.0.1"
	defaultProxyPort   = 7928
	defaultRefreshMin  = 360
	defaultProbeMin    = 60
	defaultMaxRows     = 300
	defaultConcurrency = 5
)

type Config struct {
	Enabled             bool   `json:"enabled"`
	Mode                string `json:"mode"`
	Country             string `json:"country"`
	CountryLock         string `json:"countryLock"`
	FixedNodeID         string `json:"fixedNodeId"`
	OutboundTag         string `json:"outboundTag"`
	ProxyHost           string `json:"proxyHost"`
	ProxyPort           int    `json:"proxyPort"`
	RefreshInterval     int    `json:"refreshInterval"`
	ProbeInterval       int    `json:"probeInterval"`
	FailoverPolicy      string `json:"failoverPolicy"`
	MaxProbeConcurrency int    `json:"maxProbeConcurrency"`
	MaxScanRows         int    `json:"maxScanRows"`
}

type Node struct {
	NodeID       string `json:"nodeId"`
	Country      string `json:"country"`
	CountryShort string `json:"countryShort"`
	HostName     string `json:"hostName"`
	IP           string `json:"ip"`
	Score        int    `json:"score"`
	Ping         int    `json:"ping"`
	Speed        int64  `json:"speed"`
	Sessions     int    `json:"sessions"`
	Proto        string `json:"proto"`
	RemoteHost   string `json:"remoteHost"`
	RemotePort   int    `json:"remotePort"`
	ConfigText   string `json:"configText,omitempty"`
	LatencyMs    int    `json:"latencyMs"`
	Status       string `json:"status"`
	Message      string `json:"message"`
	ExitIP       string `json:"exitIp"`
	FetchedAt    int64  `json:"fetchedAt"`
	ProbedAt     int64  `json:"probedAt"`
	Active       bool   `json:"active"`
}

type Status struct {
	Edition        Edition `json:"edition"`
	Config         Config  `json:"config"`
	State          string  `json:"state"`
	Running        bool    `json:"running"`
	ProxyOK        bool    `json:"proxyOk"`
	ProxyListening bool    `json:"proxyListening"`
	ExitIP         string  `json:"exitIp"`
	LatencyMs      int     `json:"latencyMs"`
	ActiveNodeID   string  `json:"activeNodeId"`
	LastError      string  `json:"lastError"`
	LastMessage    string  `json:"lastMessage"`
	LastFetchAt    int64   `json:"lastFetchAt"`
	LastProbeAt    int64   `json:"lastProbeAt"`
	LastSwitchAt   int64   `json:"lastSwitchAt"`
	OpenVPNPID     int     `json:"openvpnPid"`
	DataDir        string  `json:"dataDir"`
	OpenVPNPath    string  `json:"openvpnPath"`
	TunSupported   bool    `json:"tunSupported"`
	Outbound       any     `json:"outbound"`
}

type LogEntry struct {
	Level     string `json:"level"`
	Module    string `json:"module"`
	Message   string `json:"message"`
	CreatedAt int64  `json:"createdAt"`
}

type SaveConfigRequest struct {
	Enabled             *bool  `json:"enabled"`
	Mode                string `json:"mode"`
	Country             string `json:"country"`
	FixedNodeID         string `json:"fixedNodeId"`
	OutboundTag         string `json:"outboundTag"`
	ProxyHost           string `json:"proxyHost"`
	ProxyPort           int    `json:"proxyPort"`
	RefreshInterval     int    `json:"refreshInterval"`
	ProbeInterval       int    `json:"probeInterval"`
	FailoverPolicy      string `json:"failoverPolicy"`
	MaxProbeConcurrency int    `json:"maxProbeConcurrency"`
	MaxScanRows         int    `json:"maxScanRows"`
}

type ProbeRequest struct {
	NodeIDs []string `json:"nodeIds"`
	Limit   int      `json:"limit"`
}

type ExitIPResult struct {
	OK        bool   `json:"ok"`
	IP        string `json:"ip"`
	LatencyMs int    `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

type Edition struct {
	Name        string `json:"name"`
	CountryLock string `json:"countryLock"`
}

var (
	buildEditionName = "3x-ui Smart VPNGate"
	buildCountryLock = ""
)

func CurrentEdition() Edition {
	name := strings.TrimSpace(os.Getenv("XUI_VPNGATE_EDITION_NAME"))
	if name == "" {
		name = strings.TrimSpace(buildEditionName)
	}
	if name == "" {
		name = "3x-ui Smart VPNGate"
	}
	return Edition{
		Name:        name,
		CountryLock: countryLock(),
	}
}

func countryLock() string {
	raw := strings.TrimSpace(os.Getenv("XUI_VPNGATE_COUNTRY_LOCK"))
	if raw == "" {
		raw = buildCountryLock
	}
	return normalizeCountryCode(raw)
}

func normalizeCountryCode(raw string) string {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range raw {
		if r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
		}
	}
	if b.Len() > 3 {
		return b.String()[:3]
	}
	return b.String()
}

func countryMatchesLock(countryShort, country, lock string) bool {
	lock = normalizeCountryCode(lock)
	if lock == "" {
		return true
	}
	short := normalizeCountryCode(countryShort)
	long := strings.ToUpper(strings.TrimSpace(country))
	return short == lock || long == lock
}

func dataDir() string {
	if v := os.Getenv("XUI_VPNGATE_DATA_DIR"); v != "" {
		return v
	}
	base := "/etc/x-ui/vpngate"
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			base = filepath.Join(home, ".x-ui", "vpngate")
		}
	}
	return base
}

func configsDir() string { return filepath.Join(dataDir(), "configs") }

func authFile() string { return filepath.Join(dataDir(), "vpngate_auth.txt") }
