package notifier

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"gomon/internal/scheduler"
)

type Message struct {
	Subject string
	Body    string
}

// Sender adalah satu kanal pengiriman (Telegram atau email). nil = kanal nonaktif.
type Sender interface {
	Send(context.Context, Message) error
}

type job struct {
	sender Sender
	msg    Message
}

// Dispatcher adalah handler OnTransition scheduler: enqueue async, kirim di goroutine terpisah
// supaya worker checker tidak pernah menunggu jaringan notifikasi.
type Dispatcher struct {
	telegram Sender
	email    Sender
	queue    chan job
}

func New(telegram, email Sender) *Dispatcher {
	return &Dispatcher{
		telegram: telegram,
		email:    email,
		queue:    make(chan job, 100),
	}
}

func (d *Dispatcher) Start(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case j := <-d.queue:
			sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			if err := j.sender.Send(sendCtx, j.msg); err != nil {
				log.Printf("notifier: kirim gagal (%s): %v", j.msg.Subject, err)
			}
			cancel()
		}
	}
}

// Handle dipasang sebagai scheduler.OnTransition. Hormati flag per monitor.
func (d *Dispatcher) Handle(ev scheduler.Event) {
	msg := Format(ev)
	if ev.Monitor.NotifyTelegram && d.telegram != nil {
		d.enqueue(job{sender: d.telegram, msg: msg})
	}
	if ev.Monitor.NotifyEmail && d.email != nil {
		d.enqueue(job{sender: d.email, msg: msg})
	}
}

func (d *Dispatcher) enqueue(j job) {
	select {
	case d.queue <- j:
	default:
		// Lebih baik drop + log daripada blokir scheduler saat kanal lambat.
		log.Printf("notifier: antrean penuh, pesan dibuang (%s)", j.msg.Subject)
	}
}

func Format(ev scheduler.Event) Message {
	m := ev.Monitor
	name := strings.TrimSpace(m.Name)
	if name == "" {
		name = m.URL
	}

	state := "DOWN"
	if ev.Up {
		state = "UP"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Monitor : %s\n", name)
	fmt.Fprintf(&b, "URL     : %s\n", m.URL)
	if ev.Up {
		fmt.Fprintf(&b, "Status  : kembali online (HTTP %d, %d ms)\n", ev.Result.StatusCode, ev.Result.LatencyMS)
		if ev.Incident.ResolvedAt != nil {
			fmt.Fprintf(&b, "Downtime: %s\n", ev.Incident.ResolvedAt.Sub(ev.Incident.StartedAt).Round(time.Second))
		}
	} else {
		fmt.Fprintf(&b, "Status  : down (HTTP %d, %d ms)\n", ev.Result.StatusCode, ev.Result.LatencyMS)
		if ev.Result.Error != "" {
			fmt.Fprintf(&b, "Error   : %s\n", ev.Result.Error)
		}
	}
	fmt.Fprintf(&b, "Waktu   : %s\n", time.Now().Format(time.RFC3339))

	return Message{
		Subject: fmt.Sprintf("[Gomon] %s: %s", state, name),
		Body:    b.String(),
	}
}
