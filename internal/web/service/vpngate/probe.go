package vpngate

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func probeNodes(ctx context.Context, nodeIDs []string, limit int, concurrency int) ([]Node, error) {
	db := database.GetDB()
	var nodes []model.VpngateNode
	q := applyCountryLockQuery(db)
	if len(nodeIDs) > 0 {
		q = q.Where("node_id IN ?", nodeIDs)
	} else {
		q = q.Where("active = ? OR status <> ?", false, "unavailable")
		if limit <= 0 {
			limit = 20
		}
		q = q.Order("score DESC, ping ASC").Limit(limit)
	}
	if err := q.Find(&nodes).Error; err != nil {
		return nil, err
	}
	if concurrency <= 0 || concurrency > 20 {
		concurrency = defaultConcurrency
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make([]model.VpngateNode, 0, len(nodes))
	now := nowSec()
	for i := range nodes {
		n := nodes[i]
		_ = db.Model(&model.VpngateNode{}).Where("node_id = ?", n.NodeID).Updates(map[string]any{
			"status":    "testing",
			"message":   "testing reachability",
			"probed_at": now,
		}).Error
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			res := probeOne(ctx, n)
			_ = db.Model(&model.VpngateNode{}).Where("node_id = ?", res.NodeID).Updates(map[string]any{
				"latency_ms": res.LatencyMs,
				"status":     res.Status,
				"message":    res.Message,
				"probed_at":  res.ProbedAt,
			}).Error
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sortCandidates(results)
	out := make([]Node, 0, len(results))
	for _, n := range results {
		out = append(out, nodeFromModel(n, false))
	}
	return out, nil
}

func probeOne(ctx context.Context, n model.VpngateNode) model.VpngateNode {
	start := time.Now()
	status := "available"
	message := "tcp reachable"
	host := n.RemoteHost
	if host == "" {
		host = n.IP
	}
	port := n.RemotePort
	if port <= 0 {
		status = "unavailable"
		message = "missing remote port"
	} else {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			status = "unavailable"
			message = err.Error()
		} else {
			_ = conn.Close()
		}
	}
	latency := int(time.Since(start).Milliseconds())
	if latency <= 0 && status == "available" {
		latency = 1
	}
	if status == "unavailable" && n.Ping > 0 {
		latency = n.Ping
	}
	n.LatencyMs = latency
	n.Status = status
	n.Message = message
	n.ProbedAt = nowSec()
	return n
}
