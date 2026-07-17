package vpngate

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"
)

type httpClientViaProxy struct {
	proxy string
}

func (c *httpClientViaProxy) get(ctx context.Context, rawURL string, timeout time.Duration) (string, error) {
	proxyURL, err := url.Parse(c.proxy)
	if err != nil {
		return "", err
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "3x-ui-vpngate-health/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if err != nil {
		return "", err
	}
	return string(body), nil
}
