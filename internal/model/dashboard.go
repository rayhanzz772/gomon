package model

import "time"

type DashboardStats struct {
	Total        int64    `json:"total"`
	Up           int64    `json:"up"`
	Down         int64    `json:"down"`
	Unknown      int64    `json:"unknown"`
	AvgLatencyMS *float64 `json:"avg_latency_ms"`
	Uptime24h    *float64 `json:"uptime_24h"`
}

type DashboardMonitor struct {
	Monitor
	LastStatus     *string    `json:"last_status"`
	LastStatusCode *int       `json:"last_status_code"`
	LastLatencyMS  *int64     `json:"last_latency_ms"`
	LastCheckedAt  *time.Time `json:"last_checked_at"`
	Uptime24h      *float64   `json:"uptime_24h"`
}

type Dashboard struct {
	DashboardStats
	Monitors  []DashboardMonitor `json:"monitors"`
	Incidents []Incident         `json:"incidents"`
}
