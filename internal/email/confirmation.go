package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

type ConfirmationSender interface {
	SendEmailConfirmation(ctx context.Context, to, confirmationURL string) error
}

type SMTPConfirmationSender struct {
	Host      string
	Port      int
	Username  string
	Password  string
	FromEmail string
}

func NewSMTPConfirmationSender(host string, port int, username, password, fromEmail string) *SMTPConfirmationSender {
	return &SMTPConfirmationSender{
		Host:      strings.TrimSpace(host),
		Port:      port,
		Username:  strings.TrimSpace(username),
		Password:  password,
		FromEmail: strings.TrimSpace(fromEmail),
	}
}

func (s *SMTPConfirmationSender) SendEmailConfirmation(_ context.Context, to, confirmationURL string) error {
	to = strings.TrimSpace(to)
	confirmationURL = strings.TrimSpace(confirmationURL)
	if to == "" || confirmationURL == "" {
		return fmt.Errorf("confirmation email recipient and URL are required")
	}

	if s == nil || strings.TrimSpace(s.Host) == "" {
		slog.Warn("email confirmation link; SMTP is not configured", "email", to, "url", confirmationURL)

		return nil
	}

	from := strings.TrimSpace(s.FromEmail)
	if from == "" {
		return fmt.Errorf("smtp from email is required")
	}

	port := s.Port
	if port == 0 {
		port = 587
	}

	addr := fmt.Sprintf("%s:%d", s.Host, port)
	var auth smtp.Auth
	if s.Username != "" || s.Password != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}

	message := []byte(strings.Join([]string{
		fmt.Sprintf("From: %s", from),
		fmt.Sprintf("To: %s", to),
		"Subject: Подтвердите почту Ackordion Wiki",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"Откройте ссылку, чтобы подтвердить почту и включить вход в Ackordion Wiki:",
		confirmationURL,
		"",
		"Если вы не регистрировались, просто проигнорируйте это письмо.",
	}, "\r\n"))

	if err := smtp.SendMail(addr, auth, from, []string{to}, message); err != nil {
		return fmt.Errorf("send confirmation email: %w", err)
	}

	return nil
}
