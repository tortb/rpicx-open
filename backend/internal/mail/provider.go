package mail

import (
	"context"
	"errors"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/rpicx-open/backend/internal/security"
)

// Provider defines the interface for sending emails.
type Provider interface {
	Send(ctx context.Context, msg Message) error
}

// Message represents an email to be sent.
type Message struct {
	To       string
	Subject  string
	HTMLBody string
	TextBody string
}

// Config holds SMTP connection parameters (decrypted).
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	FromAddr string
	FromName string
	UseTLS   bool
}

// SMTPProvider sends emails via SMTP.
type SMTPProvider struct{ cfg Config }

func NewSMTPProvider(cfg Config) (*SMTPProvider, error) {
	if cfg.Host == "" || cfg.FromAddr == "" {
		return nil, errors.New("smtp host and from address are required")
	}
	if cfg.Port <= 0 {
		cfg.Port = 587
	}
	return &SMTPProvider{cfg: cfg}, nil
}

func (p *SMTPProvider) Send(ctx context.Context, msg Message) error {
	if msg.To == "" {
		return errors.New("recipient is required")
	}
	from := p.cfg.FromAddr
	if p.cfg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", p.cfg.FromName, p.cfg.FromAddr)
	}
	subject := msg.Subject
	if subject == "" {
		subject = "rpicx-open"
	}
	body := msg.TextBody
	if msg.HTMLBody != "" {
		body = msg.HTMLBody
	}

	// Build RFC 822 message
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("From: %s\r\n", from))
	sb.WriteString(fmt.Sprintf("To: %s\r\n", msg.To))
	sb.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	if msg.HTMLBody != "" {
		sb.WriteString("MIME-Version: 1.0\r\n")
		sb.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	}
	sb.WriteString("\r\n")
	sb.WriteString(body)

	addr := fmt.Sprintf("%s:%d", p.cfg.Host, p.cfg.Port)
	auth := smtp.PlainAuth("", p.cfg.Username, p.cfg.Password, p.cfg.Host)

	if p.cfg.UseTLS {
		return smtp.SendMail(addr, auth, p.cfg.FromAddr, []string{msg.To}, []byte(sb.String()))
	}
	// For non-TLS, connect directly (port 25)
	return smtp.SendMail(addr, nil, p.cfg.FromAddr, []string{msg.To}, []byte(sb.String()))
}

// RedactPassword masks an SMTP password for API responses.
func RedactPassword(s string) string { return security.RedactSecret(s) }
