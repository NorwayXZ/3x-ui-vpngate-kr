package vpngate

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func fetchCandidates(ctx context.Context, maxRows int) ([]model.VpngateNode, error) {
	if maxRows <= 0 {
		maxRows = defaultMaxRows
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "3x-ui-vpngate-gateway/1.0")
	req.Header.Set("Accept", "text/plain,*/*")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpError(resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return nil, err
	}
	nodes, err := parseRows(string(body), maxRows, countryLock())
	if err != nil {
		return nil, err
	}
	return nodes, nil
}

type httpError string

func (e httpError) Error() string { return string(e) }

func parseRows(text string, maxRows int, countryFilter string) ([]model.VpngateNode, error) {
	lines := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "*") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			line = strings.TrimPrefix(line, "#")
		}
		lines = append(lines, line)
	}
	r := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, nil
	}
	header := map[string]int{}
	for i, h := range rows[0] {
		header[h] = i
	}
	get := func(row []string, key string) string {
		i, ok := header[key]
		if !ok || i < 0 || i >= len(row) {
			return ""
		}
		return row[i]
	}
	seen := map[string]struct{}{}
	now := nowSec()
	out := make([]model.VpngateNode, 0, maxRows)
	for _, row := range rows[1:] {
		if len(out) >= maxRows {
			break
		}
		ip := strings.TrimSpace(get(row, "IP"))
		encoded := strings.TrimSpace(get(row, "OpenVPN_ConfigData_Base64"))
		if ip == "" || encoded == "" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(encoded)
		}
		if err != nil {
			continue
		}
		configText := string(raw)
		remoteHost, remotePort, proto := parseOpenVPNRemote(configText, ip)
		if remoteHost == "" || remotePort <= 0 {
			continue
		}
		countryShort := strings.ToUpper(strings.TrimSpace(get(row, "CountryShort")))
		country := strings.TrimSpace(get(row, "CountryLong"))
		if country == "" {
			country = countryShort
		}
		if !countryMatchesLock(countryShort, country, countryFilter) {
			continue
		}
		nodeID := stableNodeID(countryShort, ip, remoteHost, remotePort, proto)
		if _, ok := seen[nodeID]; ok {
			continue
		}
		seen[nodeID] = struct{}{}
		out = append(out, model.VpngateNode{
			NodeID:       nodeID,
			Country:      country,
			CountryShort: countryShort,
			HostName:     get(row, "HostName"),
			IP:           ip,
			Score:        atoi(get(row, "Score")),
			Ping:         atoi(get(row, "Ping")),
			Speed:        int64(atoi(get(row, "Speed"))),
			Sessions:     atoi(get(row, "NumVpnSessions")),
			Proto:        proto,
			RemoteHost:   remoteHost,
			RemotePort:   remotePort,
			ConfigText:   configText,
			Status:       "not_checked",
			FetchedAt:    now,
		})
	}
	return out, nil
}

func parseOpenVPNRemote(configText, fallbackIP string) (string, int, string) {
	host := fallbackIP
	port := 0
	proto := "unknown"
	for _, raw := range strings.Split(configText, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		switch strings.ToLower(parts[0]) {
		case "proto":
			if len(parts) >= 2 {
				proto = strings.ToLower(parts[1])
			}
		case "remote":
			if len(parts) >= 3 {
				host = parts[1]
				port = atoi(parts[2])
			}
			if len(parts) >= 4 {
				proto = strings.ToLower(parts[3])
			}
		}
	}
	return host, port, proto
}

func stableNodeID(country, ip, host string, port int, proto string) string {
	sum := sha1.Sum([]byte(strings.Join([]string{country, ip, host, strconv.Itoa(port), proto}, "|")))
	short := strings.ToLower(country)
	if short == "" {
		short = "xx"
	}
	return sanitizeID(short + "-" + hex.EncodeToString(sum[:])[:12])
}

func sanitizeID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
