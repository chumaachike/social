package mailer

import "embed"

//go:embed templates/*.tmpl
var FS embed.FS

const (
	UserWelcomeTemplate = "user_invitation.tmpl"
	maxRetries          = 3
	FromName            = "Social"
)

type Client interface {
	Send(templateFile, username, email string, data any, isSandbox bool) error
}
