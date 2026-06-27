package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// Sender is the general-purpose email port. Implementations are config-gated:
// when SMTP is not configured, NewSender returns a no-op that logs and returns nil.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// noOpSender is returned by NewSender when SMTP is not configured.
type noOpSender struct{}

func (noOpSender) Send(_ context.Context, to, subject, _ string) error {
	slog.Warn("email send skipped: SMTP not configured", "to", to, "subject", subject)
	return nil
}

// SMTPSender sends email via SMTP.
type SMTPSender struct {
	host      string
	port      int
	username  string
	password  string
	fromEmail string
}

// NewSender returns a config-gated Sender. When host is empty it returns a no-op
// that logs a warning and returns nil; otherwise it returns a live SMTP sender.
func NewSender(host string, port int, username, password, fromEmail string) Sender {
	if strings.TrimSpace(host) == "" {
		return noOpSender{}
	}

	return &SMTPSender{
		host:      strings.TrimSpace(host),
		port:      port,
		username:  strings.TrimSpace(username),
		password:  password,
		fromEmail: strings.TrimSpace(fromEmail),
	}
}

func (s *SMTPSender) Send(_ context.Context, to, subject, body string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("email recipient is required")
	}

	from := s.fromEmail
	if from == "" {
		return fmt.Errorf("smtp from email is required")
	}

	port := s.port
	if port == 0 {
		port = 587
	}

	addr := fmt.Sprintf("%s:%d", s.host, port)

	var auth smtp.Auth
	if s.username != "" || s.password != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}

	message := []byte(strings.Join([]string{
		fmt.Sprintf("From: %s", from),
		fmt.Sprintf("To: %s", to),
		fmt.Sprintf("Subject: %s", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n"))

	if err := smtp.SendMail(addr, auth, from, []string{to}, message); err != nil {
		return fmt.Errorf("send email: %w", err)
	}

	return nil
}
