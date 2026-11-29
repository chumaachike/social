package mailer

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/resend/resend-go/v4"
)

type ResendMailer struct {
	fromEmail    string
	sandboxEmail string
	client       *resend.Client
}

func NewResendMailer(apiKey, fromEmail, sandboxEmail string) *ResendMailer {
	return &ResendMailer{
		fromEmail:    fromEmail,
		sandboxEmail: sandboxEmail,
		client:       resend.NewClient(apiKey),
	}
}

func (m *ResendMailer) Send(templateFile, username, email string, data any, isSandbox bool) error {

	// Parse template.
	tmpl, err := template.ParseFS(FS, "templates/"+templateFile)

	if err != nil {
		return fmt.Errorf("parsing email template: %w", err)
	}

	// Configure sender and recipient.
	from := m.fromEmail
	to := email

	if isSandbox {
		from = "Social <onboarding@resend.dev>"
		to = m.sandboxEmail
	}

	// Temporary debugging
	fmt.Printf("From: %q\n", from)
	fmt.Printf("To: %q\n", to)
	fmt.Printf("Sandbox: %t\n", isSandbox)

	// Render subject.
	subject := new(bytes.Buffer)

	if err := tmpl.ExecuteTemplate(
		subject, "subject", data,
	); err != nil {
		return fmt.Errorf("rendering email subject: %w", err)
	}

	// Render body.
	body := new(bytes.Buffer)

	if err := tmpl.ExecuteTemplate(
		body, "body", data,
	); err != nil {
		return fmt.Errorf("rendering email body: %w", err)
	}

	params := &resend.SendEmailRequest{
		From:    from,
		To:      []string{to},
		Subject: strings.TrimSpace(subject.String()),
		Html:    body.String(),
	}

	// Send email with retries.
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		_, lastErr = m.client.Emails.Send(params)

		if lastErr == nil {
			return nil
		}

		if i < maxRetries-1 {
			time.Sleep(time.Second * time.Duration(i+1))
		}
	}

	return fmt.Errorf(
		"failed to send email after %d attempts: %w",
		maxRetries,
		lastErr,
	)
}
