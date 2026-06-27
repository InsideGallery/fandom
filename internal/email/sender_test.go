package email_test

import (
	"context"
	"testing"

	"github.com/InsideGallery/fandom/internal/email"
)

func TestNewSender_NoOpWhenDisabled(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		host string
	}{
		{name: "empty host", host: ""},
		{name: "whitespace host", host: "   "},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sender := email.NewSender(tc.host, 587, "user", "pass", "from@example.com")
			if sender == nil {
				t.Fatal("NewSender returned nil")
			}

			// No-op: must return nil without attempting a connection.
			if err := sender.Send(context.Background(), "to@example.com", "Subject", "Body"); err != nil {
				t.Fatalf("no-op Send() returned error: %v", err)
			}
		})
	}
}

func TestNewSender_SMTPAttemptsSend(t *testing.T) {
	t.Parallel()

	// Use an unreachable port to confirm the SMTP path is taken without needing a live server.
	sender := email.NewSender("localhost", 65530, "", "", "from@example.com")
	if sender == nil {
		t.Fatal("NewSender returned nil")
	}

	// A live SMTP sender must return an error when the server is unreachable.
	err := sender.Send(context.Background(), "to@example.com", "Subject", "Body")
	if err == nil {
		t.Fatal("expected connection error from unreachable SMTP server, got nil")
	}
}
