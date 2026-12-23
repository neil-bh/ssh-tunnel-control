package monitor

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RojoInfo is what one Rojo server reported on its dashboard page.
type RojoInfo struct {
	Ok         bool
	Project    string
	Version    string
	UptimeText string
	UptimeSec  int64
	Err        string
}

var statRe = regexp.MustCompile(`stat-name">([^<]+):\s*</span><span class="stat-value">([^<]+)`)
var uptimeRe = regexp.MustCompile(`(\d+)\s*(days?|d|hours?|h|mins?|m|secs?|s)\b`)

// ParseDashboard reads Project, Server Version and Server Uptime from Rojo's HTML dashboard.
// /api/rojo is msgpack, so the dashboard page is the reliable source.
func ParseDashboard(page string) (RojoInfo, error) {
	stats := map[string]string{}
	for _, m := range statRe.FindAllStringSubmatch(page, -1) {
		stats[strings.TrimSpace(m[1])] = strings.TrimSpace(m[2])
	}
	project, ok := stats["Project"]
	if !ok {
		return RojoInfo{}, errors.New("answered, but not a Rojo dashboard")
	}
	info := RojoInfo{
		Ok:         true,
		Project:    project,
		Version:    stats["Server Version"],
		UptimeText: stats["Server Uptime"],
	}
	if info.UptimeText != "" {
		info.UptimeSec = ParseUptime(info.UptimeText)
	}
	return info, nil
}

// ParseUptime sums "<n><unit>" pairs such as "8days 23h 55m 37s" or "21m 21s".
func ParseUptime(text string) int64 {
	var total int64
	for _, m := range uptimeRe.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		switch m[2][0] {
		case 'd':
			total += n * 86400
		case 'h':
			total += n * 3600
		case 'm':
			total += n * 60
		case 's':
			total += n
		}
	}
	return total
}

func fetchRojo(port int) RojoInfo {
	client := &http.Client{
		Timeout:   4 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		return RojoInfo{Err: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return RojoInfo{Err: err.Error()}
	}
	info, err := ParseDashboard(string(body))
	if err != nil {
		return RojoInfo{Err: err.Error()}
	}
	return info
}
