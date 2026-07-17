package vpngate

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func defaultSetting() model.VpngateSetting {
	setting := model.VpngateSetting{
		Id:                  1,
		Enabled:             false,
		Mode:                "auto",
		OutboundTag:         defaultOutboundTag,
		ProxyHost:           defaultProxyHost,
		ProxyPort:           defaultProxyPort,
		RefreshInterval:     defaultRefreshMin,
		ProbeInterval:       defaultProbeMin,
		FailoverPolicy:      "auto_switch",
		MaxProbeConcurrency: defaultConcurrency,
		MaxScanRows:         defaultMaxRows,
	}
	if lock := countryLock(); lock != "" {
		setting.Mode = "fixed_country"
		setting.Country = lock
	}
	return setting
}

func normalizeSetting(s model.VpngateSetting) model.VpngateSetting {
	if s.Mode == "" {
		s.Mode = "auto"
	}
	if s.Mode != "auto" && s.Mode != "fixed_country" && s.Mode != "fixed_node" {
		s.Mode = "auto"
	}
	s.Country = strings.ToUpper(strings.TrimSpace(s.Country))
	if lock := countryLock(); lock != "" {
		s.Country = lock
		if s.Mode == "" {
			s.Mode = "fixed_country"
		}
	}
	s.FixedNodeID = strings.TrimSpace(s.FixedNodeID)
	s.OutboundTag = strings.TrimSpace(s.OutboundTag)
	if s.OutboundTag == "" {
		s.OutboundTag = defaultOutboundTag
	}
	s.ProxyHost = strings.TrimSpace(s.ProxyHost)
	if s.ProxyHost == "" || s.ProxyHost == "::" || s.ProxyHost == "0.0.0.0" {
		s.ProxyHost = defaultProxyHost
	}
	if s.ProxyPort <= 0 || s.ProxyPort > 65535 {
		s.ProxyPort = defaultProxyPort
	}
	if s.RefreshInterval <= 0 {
		s.RefreshInterval = defaultRefreshMin
	}
	if s.ProbeInterval <= 0 {
		s.ProbeInterval = defaultProbeMin
	}
	if s.FailoverPolicy == "" {
		s.FailoverPolicy = "auto_switch"
	}
	if s.FailoverPolicy != "auto_switch" && s.FailoverPolicy != "retry_fixed" && s.FailoverPolicy != "stop" {
		s.FailoverPolicy = "auto_switch"
	}
	if s.MaxProbeConcurrency <= 0 || s.MaxProbeConcurrency > 20 {
		s.MaxProbeConcurrency = defaultConcurrency
	}
	if s.MaxScanRows <= 0 || s.MaxScanRows > 2000 {
		s.MaxScanRows = defaultMaxRows
	}
	return s
}

func configFromModel(s model.VpngateSetting) Config {
	s = normalizeSetting(s)
	return Config{
		Enabled:             s.Enabled,
		Mode:                s.Mode,
		Country:             s.Country,
		CountryLock:         countryLock(),
		FixedNodeID:         s.FixedNodeID,
		OutboundTag:         s.OutboundTag,
		ProxyHost:           s.ProxyHost,
		ProxyPort:           s.ProxyPort,
		RefreshInterval:     s.RefreshInterval,
		ProbeInterval:       s.ProbeInterval,
		FailoverPolicy:      s.FailoverPolicy,
		MaxProbeConcurrency: s.MaxProbeConcurrency,
		MaxScanRows:         s.MaxScanRows,
	}
}

func nodeFromModel(n model.VpngateNode, includeConfig bool) Node {
	out := Node{
		NodeID:       n.NodeID,
		Country:      n.Country,
		CountryShort: n.CountryShort,
		HostName:     n.HostName,
		IP:           n.IP,
		Score:        n.Score,
		Ping:         n.Ping,
		Speed:        n.Speed,
		Sessions:     n.Sessions,
		Proto:        n.Proto,
		RemoteHost:   n.RemoteHost,
		RemotePort:   n.RemotePort,
		LatencyMs:    n.LatencyMs,
		Status:       n.Status,
		Message:      n.Message,
		ExitIP:       n.ExitIP,
		FetchedAt:    n.FetchedAt,
		ProbedAt:     n.ProbedAt,
		Active:       n.Active,
	}
	if includeConfig {
		out.ConfigText = n.ConfigText
	}
	return out
}

func getSettingModel(tx *gorm.DB) (model.VpngateSetting, error) {
	if tx == nil {
		tx = database.GetDB()
	}
	setting := model.VpngateSetting{}
	err := tx.First(&setting, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		setting = defaultSetting()
		if createErr := tx.Create(&setting).Error; createErr != nil {
			return setting, createErr
		}
		return setting, nil
	}
	if err != nil {
		return setting, err
	}
	return normalizeSetting(setting), nil
}

func saveSettingModel(next model.VpngateSetting) (model.VpngateSetting, error) {
	db := database.GetDB()
	current, err := getSettingModel(db)
	if err != nil {
		return current, err
	}
	next.Id = 1
	next.CreatedAt = current.CreatedAt
	next.LastFetchAt = current.LastFetchAt
	next.LastProbeAt = current.LastProbeAt
	next.LastSwitchAt = current.LastSwitchAt
	next.LastSuccessNodeID = current.LastSuccessNodeID
	next = normalizeSetting(next)
	if next.Mode == "fixed_country" && next.Country == "" {
		return current, common.NewError("country is required for fixed_country mode")
	}
	if lock := countryLock(); lock != "" && next.Country != lock {
		return current, common.NewError("this VPNGate edition is locked to country:", lock)
	}
	if next.Mode == "fixed_node" && next.FixedNodeID == "" {
		return current, common.NewError("fixedNodeId is required for fixed_node mode")
	}
	if lock := countryLock(); lock != "" && next.Mode == "fixed_node" && next.FixedNodeID != "" {
		node, err := getNodeModel(next.FixedNodeID)
		if err != nil {
			return current, err
		}
		if !countryMatchesLock(node.CountryShort, node.Country, lock) {
			return current, common.NewError("fixed node is outside country lock:", lock)
		}
	}
	return next, db.Save(&next).Error
}

func upsertNodes(nodes []model.VpngateNode) error {
	if len(nodes) == 0 {
		return nil
	}
	db := database.GetDB()
	for i := range nodes {
		if strings.TrimSpace(nodes[i].NodeID) == "" {
			continue
		}
		if nodes[i].Status == "" {
			nodes[i].Status = "not_checked"
		}
		if err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "node_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"country", "country_short", "host_name", "ip", "score", "ping", "speed", "sessions",
				"proto", "remote_host", "remote_port", "config_text", "fetched_at", "updated_at",
			}),
		}).Create(&nodes[i]).Error; err != nil {
			return err
		}
	}
	return nil
}

func pruneCountryLockedNodes() {
	lock := countryLock()
	if lock == "" {
		return
	}
	_ = database.GetDB().
		Where("country_short <> ? AND UPPER(country) <> ?", lock, lock).
		Delete(&model.VpngateNode{}).Error
}

func listNodeModels() ([]model.VpngateNode, error) {
	var nodes []model.VpngateNode
	q := applyCountryLockQuery(database.GetDB())
	err := q.Order("active DESC, status ASC, latency_ms ASC, score DESC, speed DESC").Find(&nodes).Error
	return nodes, err
}

func getNodeModel(nodeID string) (model.VpngateNode, error) {
	var node model.VpngateNode
	err := database.GetDB().Where("node_id = ?", nodeID).First(&node).Error
	return node, err
}

func applyCountryLockQuery(db *gorm.DB) *gorm.DB {
	if lock := countryLock(); lock != "" {
		return db.Where("country_short = ? OR UPPER(country) = ?", lock, lock)
	}
	return db
}

func setRuntime(updates map[string]any) error {
	db := database.GetDB()
	state := model.VpngateRuntimeState{Id: 1}
	_ = db.FirstOrCreate(&state, model.VpngateRuntimeState{Id: 1}).Error
	return db.Model(&model.VpngateRuntimeState{}).Where("id = 1").Updates(updates).Error
}

func getRuntime() model.VpngateRuntimeState {
	var state model.VpngateRuntimeState
	_ = database.GetDB().FirstOrCreate(&state, model.VpngateRuntimeState{Id: 1}).Error
	return state
}

func addLog(level, module, message string) {
	msg := sanitizeLog(message)
	entry := model.VpngateLog{
		Level:   strings.ToUpper(strings.TrimSpace(level)),
		Module:  strings.TrimSpace(module),
		Message: msg,
	}
	if entry.Level == "" {
		entry.Level = "INFO"
	}
	if entry.Module == "" {
		entry.Module = "VPNGate"
	}
	db := database.GetDB()
	if db == nil {
		return
	}
	_ = db.Create(&entry).Error
	_ = db.Exec(`DELETE FROM vpngate_logs WHERE id NOT IN (SELECT id FROM vpngate_logs ORDER BY created_at DESC LIMIT 800)`).Error
}

func readLogs(limit int) ([]LogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var rows []model.VpngateLog
	if err := database.GetDB().Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]LogEntry, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		out = append(out, LogEntry{
			Level:     rows[i].Level,
			Module:    rows[i].Module,
			Message:   rows[i].Message,
			CreatedAt: rows[i].CreatedAt,
		})
	}
	return out, nil
}

func sortCandidates(nodes []model.VpngateNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.Status != b.Status {
			return a.Status == "available"
		}
		al := a.LatencyMs
		if al <= 0 {
			al = 999999
		}
		bl := b.LatencyMs
		if bl <= 0 {
			bl = 999999
		}
		if al != bl {
			return al < bl
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Speed != b.Speed {
			return a.Speed > b.Speed
		}
		return a.Sessions < b.Sessions
	})
}

func nowSec() int64 { return time.Now().Unix() }
