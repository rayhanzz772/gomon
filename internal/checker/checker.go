package checker

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gomon/internal/model"
)

const (
	StatusUp   = "up"
	StatusDown = "down"
)

type Result struct {
	Status       string
	StatusCode   int
	LatencyMS    int64
	Error        string
	SSLExpiresAt *time.Time
}

func Check(ctx context.Context, m model.Monitor) Result {
	timeout := time.Duration(m.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	u, err := url.Parse(m.URL)
	if err != nil || u.Host == "" {
		return Result{Status: StatusDown, Error: "invalid url"}
	}

	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(m.Method), m.URL, nil)
	if err != nil {
		return Result{Status: StatusDown, Error: truncate(err.Error())}
	}
	if req.Method == "" {
		req.Method = http.MethodGet
	}

	client := &http.Client{
		Timeout: timeout,
		// Status redirect adalah jawaban target: jangan ikuti, bandingkan dengan expected_status.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		result := Result{Status: StatusDown, LatencyMS: latency, Error: truncate(err.Error())}
		if u.Scheme == "https" {
			result.SSLExpiresAt = sslExpiry(ctx, u, timeout)
		}
		return result
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	latency = time.Since(start).Milliseconds()

	result := Result{
		Status:     StatusUp,
		StatusCode: resp.StatusCode,
		LatencyMS:  latency,
	}
	if resp.StatusCode != m.ExpectedStatus {
		result.Status = StatusDown
		result.Error = fmt.Sprintf("unexpected status %d, want %d", resp.StatusCode, m.ExpectedStatus)
	}

	// SSL hanya info masa berlaku; kegagalannya tidak mengubah status up/down.
	if u.Scheme == "https" {
		result.SSLExpiresAt = sslExpiry(ctx, u, timeout)
	}
	return result
}

func sslExpiry(ctx context.Context, u *url.URL, timeout time.Duration) *time.Time {
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "443"
	}

	// SkipVerify: yang dibaca hanya NotAfter, termasuk saat sertifikat sudah kedaluwarsa atau self-signed.
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		Config:    &tls.Config{ServerName: host, InsecureSkipVerify: true}, //nolint:gosec // expiry only
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil
	}
	defer conn.Close()

	state, ok := conn.(interface {
		ConnectionState() tls.ConnectionState
	})
	if !ok {
		return nil
	}
	cs := state.ConnectionState()
	if len(cs.PeerCertificates) == 0 {
		return nil
	}
	expiry := cs.PeerCertificates[0].NotAfter
	return &expiry
}

func truncate(s string) string {
	const max = 500
	if len(s) > max {
		return s[:max]
	}
	return s
}
