package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"gomon/internal/checker"
	"gomon/internal/model"
	"gomon/internal/scheduler"
)

type fakeSender struct {
	msgs []Message
}

func (f *fakeSender) Send(_ context.Context, msg Message) error {
	f.msgs = append(f.msgs, msg)
	return nil
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout menunggu %s", what)
}

func TestDispatcherRespectsMonitorFlags(t *testing.T) {
	telegram := &fakeSender{}
	email := &fakeSender{}
	d := New(telegram, email)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = d.Start(ctx) }()

	ev := scheduler.Event{
		Monitor: model.Monitor{
			ID: 1, Name: "API", URL: "https://example.com",
			NotifyTelegram: true, NotifyEmail: false,
		},
		Result: checker.Result{Status: checker.StatusDown, StatusCode: 500, Error: "unexpected status 500"},
	}
	d.Handle(ev)

	waitFor(t, "pesan telegram", func() bool { return len(telegram.msgs) == 1 })
	if len(email.msgs) != 0 {
		t.Fatalf("email terkirim padahal NotifyEmail=false: %+v", email.msgs)
	}
	if !strings.Contains(telegram.msgs[0].Subject, "DOWN") || !strings.Contains(telegram.msgs[0].Subject, "API") {
		t.Fatalf("subject = %q", telegram.msgs[0].Subject)
	}
	if !strings.Contains(telegram.msgs[0].Body, "unexpected status 500") {
		t.Fatalf("body tanpa error: %q", telegram.msgs[0].Body)
	}
}

func TestDispatcherUpIncludesDowntime(t *testing.T) {
	telegram := &fakeSender{}
	d := New(telegram, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = d.Start(ctx) }()

	started := time.Now().Add(-90 * time.Second)
	resolved := time.Now()
	d.Handle(scheduler.Event{
		Monitor: model.Monitor{Name: "API", URL: "https://example.com", NotifyTelegram: true},
		Incident: model.Incident{
			StartedAt:  started,
			ResolvedAt: &resolved,
		},
		Result: checker.Result{Status: checker.StatusUp, StatusCode: 200, LatencyMS: 12},
		Up:     true,
	})

	waitFor(t, "pesan up", func() bool { return len(telegram.msgs) == 1 })
	if !strings.Contains(telegram.msgs[0].Subject, "UP") {
		t.Fatalf("subject up = %q", telegram.msgs[0].Subject)
	}
	if !strings.Contains(telegram.msgs[0].Body, "Downtime: 1m30s") {
		t.Fatalf("body tanpa durasi downtime: %q", telegram.msgs[0].Body)
	}
}

func TestUnconfiguredChannelsAreNil(t *testing.T) {
	if NewTelegram("", "123") != nil || NewTelegram("token", "") != nil {
		t.Fatal("telegram tanpa token/chat harus nil")
	}
	if NewEmail("", "587", "", "", "a@b.c", []string{"d@e.f"}) != nil {
		t.Fatal("email tanpa host harus nil")
	}
	if NewEmail("smtp.example.com", "587", "", "", "", []string{"d@e.f"}) != nil {
		t.Fatal("email tanpa from harus nil")
	}
	if NewEmail("smtp.example.com", "587", "", "", "a@b.c", nil) != nil {
		t.Fatal("email tanpa penerima harus nil")
	}
}

func TestTelegramSend(t *testing.T) {
	var gotPath string
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sender := NewTelegram("TOKEN123", "42")
	tg, ok := sender.(*Telegram)
	if !ok {
		t.Fatalf("NewTelegram = %T, want *Telegram", sender)
	}
	tg.BaseURL = srv.URL

	if err := tg.Send(context.Background(), Message{Subject: "DOWN: API", Body: "error"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotPath != "/botTOKEN123/sendMessage" {
		t.Fatalf("path = %q", gotPath)
	}
	if payload["chat_id"] != "42" {
		t.Fatalf("chat_id = %v, want 42", payload["chat_id"])
	}
	if text, _ := payload["text"].(string); !strings.Contains(text, "DOWN: API") || !strings.Contains(text, "error") {
		t.Fatalf("text = %q", text)
	}
}

func TestTelegramSendNon200IsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad chat"))
	}))
	defer srv.Close()

	tg := NewTelegram("TOKEN", "42").(*Telegram)
	tg.BaseURL = srv.URL

	err := tg.Send(context.Background(), Message{Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("err = %v, want status 400", err)
	}
}

func TestEmailSendBuildsMessage(t *testing.T) {
	sender := NewEmail("smtp.example.com", "587", "user", "secret", "from@example.com", []string{"to@example.com"})
	em, ok := sender.(*Email)
	if !ok {
		t.Fatalf("NewEmail = %T, want *Email", sender)
	}

	var gotAddr, gotFrom string
	var gotTo []string
	var gotMsg []byte
	em.sendMail = func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
		gotAddr, gotFrom, gotTo, gotMsg = addr, from, to, append([]byte(nil), msg...)
		if auth == nil {
			t.Error("auth nil, want PlainAuth untuk username terisi")
		}
		return nil
	}

	err := em.Send(context.Background(), Message{Subject: "DOWN: API\nX-Injected: 1", Body: "error body"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotAddr != "smtp.example.com:587" || gotFrom != "from@example.com" || len(gotTo) != 1 || gotTo[0] != "to@example.com" {
		t.Fatalf("addr=%q from=%q to=%v", gotAddr, gotFrom, gotTo)
	}
	text := string(gotMsg)
	if !strings.Contains(text, "Subject: DOWN: API X-Injected: 1") {
		t.Fatalf("header injection tidak dinetralkan:\n%s", text)
	}
	if !strings.Contains(text, "error body") {
		t.Fatalf("body hilang:\n%s", text)
	}
}
