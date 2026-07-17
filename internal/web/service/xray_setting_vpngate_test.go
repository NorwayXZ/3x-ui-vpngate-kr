package service

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
)

func TestUpsertSocksOutboundAddsAndReplaces(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "x-ui.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB() error = %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	svc := XraySettingService{}
	if err := svc.UpsertSocksOutbound("vpngate-gateway", "127.0.0.1", 7928); err != nil {
		t.Fatalf("UpsertSocksOutbound() add error = %v", err)
	}
	if err := svc.UpsertSocksOutbound("vpngate-gateway", "127.0.0.1", 7929); err != nil {
		t.Fatalf("UpsertSocksOutbound() replace error = %v", err)
	}

	raw, err := svc.GetXrayConfigTemplate()
	if err != nil {
		t.Fatalf("GetXrayConfigTemplate() error = %v", err)
	}
	var cfg struct {
		Outbounds []struct {
			Tag      string `json:"tag"`
			Protocol string `json:"protocol"`
			Settings struct {
				Servers []struct {
					Address string `json:"address"`
					Port    int    `json:"port"`
					Users   []any  `json:"users"`
				} `json:"servers"`
			} `json:"settings"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	var matches int
	var port int
	for _, outbound := range cfg.Outbounds {
		if outbound.Tag != "vpngate-gateway" {
			continue
		}
		matches++
		if outbound.Protocol != "socks" {
			t.Fatalf("protocol = %q, want socks", outbound.Protocol)
		}
		if len(outbound.Settings.Servers) != 1 {
			t.Fatalf("servers len = %d, want 1", len(outbound.Settings.Servers))
		}
		port = outbound.Settings.Servers[0].Port
	}
	if matches != 1 {
		t.Fatalf("matches = %d, want 1", matches)
	}
	if port != 7929 {
		t.Fatalf("port = %d, want 7929", port)
	}
}
