package notifier

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"
	"time"
)

type Email struct {
	Addr     string
	Username string
	Password string
	From     string
	To       []string

	sendMail func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error
}

// NewEmail return nil bila SMTP/from/to tidak lengkap: server tetap boot tanpa email.
func NewEmail(host, port, username, password, from string, to []string) Sender {
	if host == "" || from == "" || len(to) == 0 {
		return nil
	}
	if port == "" {
		port = "587"
	}
	return &Email{
		Addr:     host + ":" + port,
		Username: username,
		Password: password,
		From:     from,
		To:       to,
		sendMail: smtp.SendMail,
	}
}

func (e *Email) Send(_ context.Context, msg Message) error {
	var auth smtp.Auth
	if e.Username != "" {
		host := e.Addr
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
		auth = smtp.PlainAuth("", e.Username, e.Password, host)
	}
	return e.sendMail(e.Addr, auth, e.From, e.To, e.buildMessage(msg))
}

func (e *Email) buildMessage(msg Message) []byte {
	// Cegah header injection dari nama monitor.
	subject := strings.NewReplacer("\r", " ", "\n", " ").Replace(msg.Subject)
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", e.From)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(e.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString(msg.Body)
	return []byte(b.String())
}
