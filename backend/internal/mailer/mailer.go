// Package mailer sends outbound email over SMTP using only the standard
// library. It supports plain SMTP (for local capture tools like Mailpit),
// STARTTLS, and implicit TLS, with optional authentication.
package mailer

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Config describes how to reach and authenticate with an SMTP server.
type Config struct {
	// Host and Port identify the SMTP server. Typical ports: 1025 (Mailpit),
	// 587 (submission with STARTTLS), 465 (implicit TLS).
	Host string
	Port string
	// Username and Password are optional SMTP auth credentials. When Username
	// is empty no AUTH is attempted, which is what local capture tools expect.
	Username string
	Password string
	// From is the envelope and header sender address.
	From string
	// TLSMode is one of "none" (plaintext — only for local capture),
	// "starttls" (upgrade after connect, required for port 587), or
	// "tls" (implicit TLS from the start, for port 465).
	TLSMode string
	// Timeout bounds connect and send operations.
	Timeout time.Duration
}

// Sender delivers messages to an SMTP server. It is safe for use by one
// goroutine at a time per call; concurrent Send calls are independent.
type Sender struct {
	cfg Config
}

// NewSender builds a Sender for the given configuration.
func NewSender(cfg Config) *Sender {
	return &Sender{cfg: cfg}
}

// Validate reports configuration problems that would make every send fail.
// It is used at startup to surface misconfiguration early, and by tests.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("SMTP host is required")
	}
	if strings.TrimSpace(c.Port) == "" {
		return fmt.Errorf("SMTP port is required")
	}
	if strings.TrimSpace(c.From) == "" {
		return fmt.Errorf("SMTP sender address is required")
	}
	switch strings.ToLower(c.TLSMode) {
	case "", "none", "starttls", "tls":
	default:
		return fmt.Errorf("SMTP TLS mode %q is not one of none, starttls, tls", c.TLSMode)
	}
	return nil
}

// Send delivers one plain-text message. The body is dot-escaped and the
// message includes minimal MIME headers so mail clients render it sanely.
func (s *Sender) Send(toAddress, subject, body string) error {
	if strings.TrimSpace(toAddress) == "" {
		return fmt.Errorf("recipient address is required")
	}
	if err := s.cfg.Validate(); err != nil {
		return err
	}

	addr := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	timeout := s.cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	mode := strings.ToLower(s.cfg.TLSMode)

	var client *smtp.Client
	if mode == "tls" {
		tlsConn, err := tls.DialWithDialer(&net.Dialer{Timeout: timeout}, "tcp", addr, &tls.Config{
			ServerName: s.cfg.Host,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return fmt.Errorf("connecting to SMTP server: %w", err)
		}
		var clientErr error
		client, clientErr = smtp.NewClient(tlsConn, s.cfg.Host)
		if clientErr != nil {
			tlsConn.Close()
			return fmt.Errorf("starting SMTP session: %w", err)
		}
	} else {
		conn, err := net.DialTimeout("tcp", addr, timeout)
		if err != nil {
			return fmt.Errorf("connecting to SMTP server: %w", err)
		}
		conn.SetDeadline(time.Now().Add(timeout))
		var cErr error
		client, cErr = smtp.NewClient(conn, s.cfg.Host)
		if cErr != nil {
			conn.Close()
			return fmt.Errorf("starting SMTP session: %w", cErr)
		}
	}
	defer client.Close()

	if mode == "starttls" {
		if err := client.StartTLS(&tls.Config{
			ServerName: s.cfg.Host,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("starting TLS: %w", err)
		}
	}

	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("authenticating to SMTP server: %w", err)
		}
	}

	if err := client.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("setting sender: %w", err)
	}
	if err := client.Rcpt(toAddress); err != nil {
		return fmt.Errorf("setting recipient: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("starting message body: %w", err)
	}
	message := buildMessage(s.cfg.From, toAddress, subject, body)
	if _, err := writer.Write([]byte(message)); err != nil {
		return fmt.Errorf("writing message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finishing message: %w", err)
	}

	return client.Quit()
}

// buildMessage assembles a minimal RFC 5322 plain-text message. Header values
// are sanitized against header injection by stripping CR/LF.
func buildMessage(from, to, subject, body string) string {
	clean := func(v string) string {
		return strings.ReplaceAll(strings.ReplaceAll(v, "\r", " "), "\n", " ")
	}
	var b strings.Builder
	b.WriteString("From: " + clean(from) + "\r\n")
	b.WriteString("To: " + clean(to) + "\r\n")
	b.WriteString("Subject: " + clean(subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("\r\n")
	// Normalize body line endings to CRLF as SMTP requires.
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\n", "\r\n")
	b.WriteString(normalized)
	if !strings.HasSuffix(normalized, "\r\n") {
		b.WriteString("\r\n")
	}
	return b.String()
}
