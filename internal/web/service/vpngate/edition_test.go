package vpngate

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNormalizeCountryCode(t *testing.T) {
	tests := map[string]string{
		" jp ": "JP",
		"kr":   "KR",
		"u-s":  "US",
		"abcd": "ABC",
		"12":   "",
	}
	for in, want := range tests {
		if got := normalizeCountryCode(in); got != want {
			t.Fatalf("normalizeCountryCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRowsAppliesCountryFilter(t *testing.T) {
	cfg := base64.StdEncoding.EncodeToString([]byte("client\nproto tcp\nremote 203.0.113.10 443 tcp\n"))
	text := strings.Join([]string{
		"*vpn_servers",
		"#HostName,IP,Score,Ping,Speed,CountryLong,CountryShort,NumVpnSessions,Uptime,TotalUsers,TotalTraffic,LogType,Operator,Message,OpenVPN_ConfigData_Base64",
		"jp.example,203.0.113.10,10,20,1000,Japan,JP,1,0,0,0,2,,, " + cfg,
		"kr.example,203.0.113.20,10,20,1000,Korea Republic of,KR,1,0,0,0,2,,, " + cfg,
	}, "\n")

	nodes, err := parseRows(text, 20, "JP")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("len(nodes) = %d, want 1", len(nodes))
	}
	if nodes[0].CountryShort != "JP" {
		t.Fatalf("country = %q, want JP", nodes[0].CountryShort)
	}
}
