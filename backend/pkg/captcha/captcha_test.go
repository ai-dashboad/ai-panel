package captcha

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type fakeDoer struct {
	status int
	body   string
	err    error
	got    url.Values
	calls  int
}

func (f *fakeDoer) Do(r *http.Request) (*http.Response, error) {
	f.calls++
	b, _ := io.ReadAll(r.Body)
	f.got, _ = url.ParseQuery(string(b))
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func TestTurnstileVerify(t *testing.T) {
	f := &fakeDoer{status: 200, body: `{"success":true}`}
	v := NewTurnstile("site", "s3cret", "https://example.invalid/verify", f)
	ok, err := v.Verify(context.Background(), "tok", "203.0.113.5")
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if f.got.Get("secret") != "s3cret" || f.got.Get("response") != "tok" || f.got.Get("remoteip") != "203.0.113.5" {
		t.Fatalf("form: %v", f.got)
	}
	if v.SiteKey() != "site" || v.Provider() != "turnstile" {
		t.Fatal("accessors")
	}

	f.body = `{"success":false,"error-codes":["invalid-input-response"]}`
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err != nil {
		t.Fatalf("rejected token: ok=%v err=%v", ok, err)
	}
	if f.got.Has("remoteip") {
		t.Fatal("remoteip must be omitted when unknown")
	}

	calls := f.calls
	for _, tok := range []string{"", "   ", strings.Repeat("x", maxTokenLen+1)} {
		if ok, err := v.Verify(context.Background(), tok, ""); ok || err != nil {
			t.Fatalf("token %.5q: ok=%v err=%v", tok, ok, err)
		}
	}
	if f.calls != calls {
		t.Fatal("empty/oversized tokens must not reach the provider")
	}

	// transport and provider failures are errors (callers fail closed) and never leak the secret
	f.err = io.ErrUnexpectedEOF
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("transport error: ok=%v err=%v", ok, err)
	}
	f.err, f.status = nil, 500
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil {
		t.Fatalf("500: ok=%v err=%v", ok, err)
	}
	f.status, f.body = 200, `<html>`
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil {
		t.Fatalf("garbage: ok=%v err=%v", ok, err)
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv(EnvSiteKey, "")
	t.Setenv(EnvSecret, "")
	if FromEnv() != nil {
		t.Fatal("unconfigured must be nil")
	}
	t.Setenv(EnvSiteKey, "site")
	if FromEnv() != nil {
		t.Fatal("site key alone is not enough")
	}
	t.Setenv(EnvSecret, "secret")
	if v := FromEnv(); v == nil || v.SiteKey() != "site" {
		t.Fatal("configured")
	}
}
