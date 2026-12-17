package notify

import (
	"fmt"
	"log/slog"
	"net/smtp"
	"os"
	"strings"
)

// Mailer sends transactional emails via SMTP when configured, or logs a PHI-free
// delivery preview in development when SMTP_HOST is unset.
type Mailer struct {
	host string
	port string
	user string
	pass string
	from string
}

func NewMailerFromEnv() *Mailer {
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		from = "no-reply@careflow.local"
	}
	return &Mailer{
		host: strings.TrimSpace(os.Getenv("SMTP_HOST")),
		port: port,
		user: strings.TrimSpace(os.Getenv("SMTP_USER")),
		pass: os.Getenv("SMTP_PASS"),
		from: from,
	}
}

func (m *Mailer) Enabled() bool {
	return m != nil && m.host != ""
}

// SendAsync dispatches an email in the background so API latency stays low.
func (m *Mailer) SendAsync(to, subject, body string) {
	to = strings.TrimSpace(to)
	if to == "" {
		return
	}
	go func() {
		if !m.Enabled() {
			slog.Info("email_dev_noop", "subject", subject, "has_recipient", true)
			return
		}
		addr := m.host + ":" + m.port
		var auth smtp.Auth
		if m.user != "" {
			auth = smtp.PlainAuth("", m.user, m.pass, m.host)
		}
		msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
			m.from, to, subject, body)
		if err := smtp.SendMail(addr, auth, m.from, []string{to}, []byte(msg)); err != nil {
			slog.Warn("smtp_send_failed", "subject", subject, "err", err)
		}
	}()
}
