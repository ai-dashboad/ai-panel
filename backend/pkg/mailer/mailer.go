// Package mailer sends plain-text transactional mail (password reset, new sign-in alert) over SMTP.
//
// Standard library only (net/smtp + crypto/tls). TLS modes: "starttls" (default, port 587),
// "tls" (implicit TLS, port 465) and "none" (plain, only for a trusted local relay / tests).
// Every network step has a timeout. Credentials never appear in errors or logs.
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment variables (see docs/AUTH.md).
const (
	EnvHost     = "AI_PANEL_SMTP_HOST"
	EnvPort     = "AI_PANEL_SMTP_PORT"
	EnvUser     = "AI_PANEL_SMTP_USER"
	EnvPassword = "AI_PANEL_SMTP_PASSWORD"
	EnvFrom     = "AI_PANEL_SMTP_FROM"
	EnvTLS      = "AI_PANEL_SMTP_TLS"
)

// TLS modes.
const (
	TLSStartTLS = "starttls"
	TLSImplicit = "tls"
	TLSNone     = "none"
)

// Message is one outgoing mail. Body is plain text (UTF-8).
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers a message. Tests inject a fake; production uses *SMTP.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Config is the SMTP connection setup.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string // "Name <addr@host>" or "addr@host"
	TLS      string // starttls | tls | none
	Timeout  time.Duration
	// InsecureSkipVerify disables certificate verification (tests with self-signed servers only).
	InsecureSkipVerify bool
}

// FromEnv reads the AI_PANEL_SMTP_* variables. It returns nil when SMTP is not configured
// (host or from missing), which callers treat as "mail disabled".
func FromEnv() *SMTP {
	host := strings.TrimSpace(os.Getenv(EnvHost))
	from := strings.TrimSpace(os.Getenv(EnvFrom))
	if host == "" || from == "" {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv(EnvTLS)))
	switch mode {
	case TLSStartTLS, TLSImplicit, TLSNone:
	default:
		mode = TLSStartTLS
	}
	port := 587
	if mode == TLSImplicit {
		port = 465
	}
	if v := strings.TrimSpace(os.Getenv(EnvPort)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	return New(Config{
		Host: host, Port: port, From: from, TLS: mode,
		User: os.Getenv(EnvUser), Password: os.Getenv(EnvPassword),
	})
}

// SMTP is the net/smtp based Sender.
type SMTP struct{ cfg Config }

// New validates nothing network-wise; it only normalises defaults.
func New(cfg Config) *SMTP {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.TLS == "" {
		cfg.TLS = TLSStartTLS
	}
	return &SMTP{cfg: cfg}
}

// Addr is host:port (no credentials).
func (s *SMTP) Addr() string { return net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)) }

// ErrInvalidMessage is returned for header-injection attempts or malformed addresses.
var ErrInvalidMessage = errors.New("mailer: invalid message")

// Send delivers m. The context bounds the whole exchange (in addition to the per-step timeout).
func (s *SMTP) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("mailer: bad from address")
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil || hasCRLF(m.To) || hasCRLF(m.Subject) {
		return ErrInvalidMessage
	}
	msg := buildMessage(from, to, m)

	dialer := &net.Dialer{Timeout: s.cfg.Timeout}
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: s.cfg.InsecureSkipVerify} //nolint:gosec
	var conn net.Conn
	if s.cfg.TLS == TLSImplicit {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", s.Addr())
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.Addr())
	}
	if err != nil {
		return fmt.Errorf("mailer: connect: %w", sanitize(err))
	}
	deadline := time.Now().Add(s.cfg.Timeout * 3)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	// closing the connection on ctx cancel unblocks any pending read/write
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mailer: greeting: %w", sanitize(err))
	}
	defer c.Close()
	if s.cfg.TLS == TLSStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mailer: server does not offer STARTTLS (set AI_PANEL_SMTP_TLS=none only for a trusted relay)")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("mailer: starttls: %w", sanitize(err))
		}
	}
	if s.cfg.User != "" {
		// PlainAuth refuses to send credentials over an unencrypted, non-localhost connection.
		if err := c.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mailer: auth: %w", sanitize(err))
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return fmt.Errorf("mailer: MAIL FROM: %w", sanitize(err))
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("mailer: RCPT TO: %w", sanitize(err))
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA: %w", sanitize(err))
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mailer: write: %w", sanitize(err))
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: send: %w", sanitize(err))
	}
	_ = c.Quit()
	return nil
}

func hasCRLF(s string) bool { return strings.ContainsAny(s, "\r\n") }

// sanitize drops anything that could echo credentials (net/smtp errors can quote server text).
func sanitize(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return errors.New("timeout")
	}
	s := err.Error()
	if len(s) > 120 {
		s = s[:120]
	}
	return errors.New(strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, s))
}

func buildMessage(from, to *mail.Address, m Message) []byte {
	var b strings.Builder
	b.WriteString("From: " + from.String() + "\r\n")
	b.WriteString("To: " + to.String() + "\r\n")
	b.WriteString("Subject: " + encodeHeader(m.Subject) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("Auto-Submitted: auto-generated\r\n\r\n")
	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

func encodeHeader(s string) string {
	for _, r := range s {
		if r > 126 {
			return mimeQ(s)
		}
	}
	return s
}
