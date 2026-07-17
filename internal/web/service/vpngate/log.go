package vpngate

import (
	"regexp"
	"strings"
)

var secretLineRE = regexp.MustCompile(`(?i)(password|token|secret|private[_ -]?key)\s*[:=]\s*\S+`)

func sanitizeLog(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = secretLineRE.ReplaceAllString(s, "$1=<redacted>")
	if len(s) > 1000 {
		s = s[:1000] + "..."
	}
	return s
}
