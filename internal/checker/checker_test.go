package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gomon/internal/model"
)

func monitorFor(url string) model.Monitor {
	return model.Monitor{
		URL:            url,
		Method:         http.MethodGet,
		TimeoutMS:      2000,
		ExpectedStatus: 200,
	}
}

func TestCheckUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	got := Check(context.Background(), monitorFor(srv.URL))

	if got.Status != StatusUp {
		t.Fatalf("status = %q, want %q (error %q)", got.Status, StatusUp, got.Error)
	}
	if got.StatusCode != http.StatusOK {
		t.Fatalf("status_code = %d, want 200", got.StatusCode)
	}
	if got.LatencyMS < 0 {
		t.Fatalf("latency = %d, want >= 0", got.LatencyMS)
	}
}

func TestCheckDownOnUnexpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	got := Check(context.Background(), monitorFor(srv.URL))

	if got.Status != StatusDown || got.StatusCode != http.StatusInternalServerError {
		t.Fatalf("result = %+v, want down/500", got)
	}
	if got.Error == "" {
		t.Fatal("error kosong, want alasan down")
	}
}

func TestCheckRespectsExpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()

	m := monitorFor(srv.URL)
	m.ExpectedStatus = http.StatusTeapot

	if got := Check(context.Background(), m); got.Status != StatusUp {
		t.Fatalf("status = %q, want up untuk expected 418", got.Status)
	}
}

func TestCheckDoesNotFollowRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer srv.Close()

	got := Check(context.Background(), monitorFor(srv.URL))

	if got.Status != StatusDown || got.StatusCode != http.StatusFound {
		t.Fatalf("result = %+v, want down/302 (redirect harus tidak diikuti)", got)
	}
}

func TestCheckTimeoutIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	m := monitorFor(srv.URL)
	m.TimeoutMS = 50

	got := Check(context.Background(), m)

	if got.Status != StatusDown {
		t.Fatalf("status = %q, want down saat timeout", got.Status)
	}
	if got.Error == "" {
		t.Fatal("error kosong, want pesan timeout")
	}
}

func TestCheckInvalidURL(t *testing.T) {
	got := Check(context.Background(), monitorFor("://tidak-valid"))

	if got.Status != StatusDown {
		t.Fatalf("status = %q, want down", got.Status)
	}
}

func TestCheckSSLExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	got := Check(context.Background(), monitorFor(srv.URL))

	if got.SSLExpiresAt == nil {
		t.Fatalf("ssl_expires_at nil, want terisi (result %+v)", got)
	}
	if !got.SSLExpiresAt.After(time.Now()) {
		t.Fatalf("ssl expiry = %v, want di masa depan", got.SSLExpiresAt)
	}
}
