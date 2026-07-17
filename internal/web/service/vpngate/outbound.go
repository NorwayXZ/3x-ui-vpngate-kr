package vpngate

import "strings"

func OutboundFromConfig(cfg Config) map[string]any {
	host := strings.TrimSpace(cfg.ProxyHost)
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	port := cfg.ProxyPort
	if port <= 0 || port > 65535 {
		port = defaultProxyPort
	}
	tag := strings.TrimSpace(cfg.OutboundTag)
	if tag == "" {
		tag = defaultOutboundTag
	}
	return map[string]any{
		"tag":      tag,
		"protocol": "socks",
		"settings": map[string]any{
			"servers": []map[string]any{
				{
					"address": host,
					"port":    port,
					"users":   []any{},
				},
			},
		},
	}
}

func RuntimeOutbound() (map[string]any, bool) {
	setting, err := getSettingModel(nil)
	if err != nil || !setting.Enabled {
		return nil, false
	}
	return OutboundFromConfig(configFromModel(setting)), true
}

func RuntimeOutboundTag() (string, bool) {
	setting, err := getSettingModel(nil)
	if err != nil || !setting.Enabled {
		return "", false
	}
	cfg := configFromModel(setting)
	return cfg.OutboundTag, true
}
