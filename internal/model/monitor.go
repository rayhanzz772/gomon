package model

import (
	"errors"
	"time"
)

var (
	ErrMonitorNotFound     = errors.New("monitor not found")
	ErrInvalidInput        = errors.New("invalid input")
	ErrMonitorLimitReached = errors.New("monitor limit reached")
)

type Monitor struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	URL             string     `json:"url"`
	Method          string     `json:"method"`
	IntervalSeconds int        `json:"interval_seconds"`
	TimeoutMS       int        `json:"timeout_ms"`
	ExpectedStatus  int        `json:"expected_status"`
	Enabled         bool       `json:"enabled"`
	NotifyTelegram  bool       `json:"notify_telegram"`
	NotifyEmail     bool       `json:"notify_email"`
	SSLExpiresAt    *time.Time `json:"ssl_expires_at"`
	NextCheckAt     time.Time  `json:"next_check_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Pointer dipakai supaya field yang tidak dikirim klien tidak diam-diam jadi false.
type MonitorInput struct {
	Name            string `json:"name" binding:"required"`
	URL             string `json:"url" binding:"required,url"`
	Method          string `json:"method"`
	IntervalSeconds int    `json:"interval_seconds"`
	TimeoutMS       int    `json:"timeout_ms"`
	ExpectedStatus  int    `json:"expected_status"`
	Enabled         *bool  `json:"enabled"`
	NotifyTelegram  *bool  `json:"notify_telegram"`
	NotifyEmail     *bool  `json:"notify_email"`
}

type Check struct {
	ID         int64     `json:"id"`
	MonitorID  int64     `json:"monitor_id"`
	Status     string    `json:"status"`
	StatusCode *int      `json:"status_code"`
	LatencyMS  *int64    `json:"latency_ms"`
	Error      *string   `json:"error"`
	CheckedAt  time.Time `json:"checked_at"`
}

// HistoryBucket adalah agregat checks dalam satu bucket waktu (per jam).
type HistoryBucket struct {
	Start        time.Time `json:"start"`
	Total        int       `json:"total"`
	Up           int       `json:"up"`
	AvgLatencyMS *float64  `json:"avg_latency_ms"`
}

type Incident struct {
	ID             int64      `json:"id"`
	MonitorID      int64      `json:"monitor_id"`
	MonitorName    string     `json:"monitor_name,omitempty"`
	Cause          string     `json:"cause"`
	LastError      *string    `json:"last_error"`
	LastStatusCode *int       `json:"last_status_code"`
	StartedAt      time.Time  `json:"started_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
}
