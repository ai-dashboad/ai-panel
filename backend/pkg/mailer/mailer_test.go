package mailer

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a tiny in-process SMTP server (plain, STARTTLS or implicit TLS).
type fakeSMTP struct {
	ln       net.Listener
	mode     string // none | starttls | tls
	hang     bool   // accept and never speak
	mu       sync.Mutex
	from, to string
	auth     string // decoded AUTH PLAIN payload
	data     string
	sawTLS   bool
}

func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func startSMTP(t *testing.T, mode string, hang bool) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSMTP{ln: ln, mode: mode, hang: hang}
	cert := selfSigned(t)
	tcfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	if mode == TLSImplicit {
		s.ln = tls.NewListener(ln, tcfg)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := s.ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c, tcfg)
		}
	}()
	return s
}

func (s *fakeSMTP) port() int { return s.ln.Addr().(*net.TCPAddr).Port }

func (s *fakeSMTP) serve(c net.Conn, tcfg *tls.Config) {
	defer c.Close()
	if s.hang {
		time.Sleep(5 * time.Second)
		return
	}
	if _, ok := c.(*tls.Conn); ok {
		s.mu.Lock()
		s.sawTLS = true
		s.mu.Unlock()
	}
	rd := bufio.NewReader(c)
	say := func(l string) { _, _ = c.Write([]byte(l + "\r\n")) }
	say("220 localhost ready")
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		up := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(up, "EHLO"):
			say("250-localhost")
			if s.mode == TLSStartTLS && !s.tlsOn(c) {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case up == "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(c, tcfg)
			if err := tc.Handshake(); err != nil {
				return
			}
			s.mu.Lock()
			s.sawTLS = true
			s.mu.Unlock()
			c = tc
			rd = bufio.NewReader(tc)
			say = func(l string) { _, _ = tc.Write([]byte(l + "\r\n")) }
		case strings.HasPrefix(up, "AUTH PLAIN"):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(cmd[len("AUTH PLAIN"):]))
			s.mu.Lock()
			s.auth = strings.ReplaceAll(string(raw), "\x00", "|")
			s.mu.Unlock()
			say("235 ok")
		case strings.HasPrefix(up, "MAIL FROM:"):
			s.mu.Lock()
			s.from = cmd
			s.mu.Unlock()
			say("250 ok")
		case strings.HasPrefix(up, "RCPT TO:"):
			s.mu.Lock()
			s.to = cmd
			s.mu.Unlock()
			say("250 ok")
		case up == "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := rd.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			say("250 queued")
		case up == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (s *fakeSMTP) tlsOn(c net.Conn) bool { _, ok := c.(*tls.Conn); return ok }

func TestSendPlainWithAuth(t *testing.T) {
	srv := startSMTP(t, TLSNone, false)
	m := New(Config{Host: "127.0.0.1", Port: srv.port(), User: "u", Password: "p4ss", From: "AI Panel <noreply@example.test>", TLS: TLSNone})
	err := m.Send(context.Background(), Message{To: "bob@example.test", Subject: "Hello 你好", Body: "line1\nline2"})
	if err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if !strings.Contains(srv.from, "<noreply@example.test>") || !strings.Contains(srv.to, "<bob@example.test>") {
		t.Fatalf("envelope: %q %q", srv.from, srv.to)
	}
	if srv.auth != "|u|p4ss" {
		t.Fatalf("auth: %q", srv.auth)
	}
	for _, want := range []string{"Subject: =?UTF-8?", "Content-Type: text/plain; charset=UTF-8", "line1\r\nline2\r\n", "To: <bob@example.test>"} {
		if !strings.Contains(srv.data, want) {
			t.Fatalf("message lacks %q:\n%s", want, srv.data)
		}
	}
}

func TestSendStartTLSAndImplicitTLS(t *testing.T) {
	for _, mode := range []string{TLSStartTLS, TLSImplicit} {
		srv := startSMTP(t, mode, false)
		m := New(Config{Host: "localhost", Port: srv.port(), From: "noreply@example.test", TLS: mode, InsecureSkipVerify: true})
		if err := m.Send(context.Background(), Message{To: "bob@example.test", Subject: "s", Body: "b"}); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		srv.mu.Lock()
		if !srv.sawTLS || !strings.Contains(srv.data, "Subject: s") {
			t.Fatalf("%s: tls=%v data=%q", mode, srv.sawTLS, srv.data)
		}
		srv.mu.Unlock()
	}
}

func TestStartTLSRequiredButMissing(t *testing.T) {
	srv := startSMTP(t, TLSNone, false) // does not advertise STARTTLS
	m := New(Config{Host: "127.0.0.1", Port: srv.port(), From: "noreply@example.test", TLS: TLSStartTLS})
	if err := m.Send(context.Background(), Message{To: "bob@example.test", Subject: "s", Body: "b"}); err == nil {
		t.Fatal("must refuse to downgrade to plaintext")
	}
}

func TestSendTimesOut(t *testing.T) {
	srv := startSMTP(t, TLSNone, true)
	m := New(Config{Host: "127.0.0.1", Port: srv.port(), From: "noreply@example.test", TLS: TLSNone, Timeout: 300 * time.Millisecond})
	st := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	if err := m.Send(ctx, Message{To: "bob@example.test", Subject: "s", Body: "b"}); err == nil {
		t.Fatal("expected a timeout")
	}
	if time.Since(st) > 3*time.Second {
		t.Fatalf("took %v", time.Since(st))
	}
}

func TestRejectsHeaderInjectionAndBadAddresses(t *testing.T) {
	srv := startSMTP(t, TLSNone, false)
	m := New(Config{Host: "127.0.0.1", Port: srv.port(), From: "noreply@example.test", TLS: TLSNone})
	for _, msg := range []Message{
		{To: "bob@example.test\r\nBcc: evil@example.test", Subject: "s", Body: "b"},
		{To: "bob@example.test", Subject: "s\r\nBcc: evil@example.test", Body: "b"},
		{To: "not an address", Subject: "s", Body: "b"},
		{To: "", Subject: "s", Body: "b"},
	} {
		if err := m.Send(context.Background(), msg); err == nil {
			t.Fatalf("accepted %+v", msg)
		}
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.data != "" {
		t.Fatal("nothing may reach the server")
	}
	bad := New(Config{Host: "127.0.0.1", Port: srv.port(), From: "broken", TLS: TLSNone})
	if err := bad.Send(context.Background(), Message{To: "bob@example.test", Subject: "s", Body: "b"}); err == nil {
		t.Fatal("bad from address")
	}
}

func TestConnectionFailureDoesNotLeakCredentials(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	m := New(Config{Host: "127.0.0.1", Port: port, User: "u", Password: "topsecret", From: "a@example.test", TLS: TLSNone, Timeout: time.Second})
	err := m.Send(context.Background(), Message{To: "bob@example.test", Subject: "s", Body: "b"})
	if err == nil || strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("err=%v", err)
	}
}

func TestFromEnv(t *testing.T) {
	for _, k := range []string{EnvHost, EnvPort, EnvUser, EnvPassword, EnvFrom, EnvTLS} {
		t.Setenv(k, "")
	}
	if FromEnv() != nil {
		t.Fatal("unconfigured must be nil")
	}
	t.Setenv(EnvHost, "smtp.example.test")
	if FromEnv() != nil {
		t.Fatal("host without from is not configured")
	}
	t.Setenv(EnvFrom, "noreply@example.test")
	m := FromEnv()
	if m == nil || m.Addr() != "smtp.example.test:587" || m.cfg.TLS != TLSStartTLS {
		t.Fatalf("defaults: %+v", m)
	}
	t.Setenv(EnvTLS, "TLS")
	if m := FromEnv(); m.Addr() != "smtp.example.test:465" || m.cfg.TLS != TLSImplicit {
		t.Fatalf("implicit tls defaults to 465: %+v", m)
	}
	t.Setenv(EnvPort, strconv.Itoa(2525))
	t.Setenv(EnvTLS, "none")
	if m := FromEnv(); m.Addr() != "smtp.example.test:2525" || m.cfg.TLS != TLSNone {
		t.Fatalf("explicit: %+v", m)
	}
	t.Setenv(EnvTLS, "bogus")
	if m := FromEnv(); m.cfg.TLS != TLSStartTLS {
		t.Fatal("unknown mode falls back to starttls")
	}
}
