package modelmap

import (
	"strings"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

func rule(id int64, pub, up, prov, groups string) data.ModelMapping {
	return data.ModelMapping{ID: id, PublicModel: pub, UpstreamModel: up, ProviderCode: prov, GroupCodes: groups, Enabled: true}
}

func TestResolve(t *testing.T) {
	rules := []data.ModelMapping{
		rule(1, "claude-*", "vendor/claude-*", "", ""),
		rule(2, "claude-3-*", "c3/*", "", ""),
		rule(3, "claude-3-opus", "opus-exact", "", ""),
		rule(4, "gpt-4", "gpt-4o", "openai", ""),
		rule(5, "gpt-4", "gpt-4-azure", "azure", ""),
		rule(6, "gpt-5", "gpt-5x", "", "admin"),
	}
	cases := []struct {
		public, provider string
		groups           []string
		want             string
		mapped           bool
	}{
		{"claude-2", "p", nil, "vendor/claude-2", true},
		{"claude-3-haiku", "p", nil, "c3/haiku", true},  // longer wildcard prefix wins
		{"claude-3-opus", "p", nil, "opus-exact", true}, // exact beats wildcard
		{"gpt-4", "openai", nil, "gpt-4o", true},        // provider scoped
		{"gpt-4", "azure", nil, "gpt-4-azure", true},
		{"gpt-4", "other", nil, "gpt-4", false},              // no rule for this provider
		{"gpt-5", "p", []string{"employee"}, "gpt-5", false}, // not in group
		{"gpt-5", "p", []string{"Admin"}, "gpt-5x", true},    // groups are case-insensitive
		{"unrelated", "p", nil, "unrelated", false},
	}
	for _, c := range cases {
		got, mapped := Resolve(rules, c.public, c.provider, c.groups)
		if got != c.want || mapped != c.mapped {
			t.Errorf("%s/%s %v: got %q,%v want %q,%v", c.public, c.provider, c.groups, got, mapped, c.want, c.mapped)
		}
	}
	disabled := rule(9, "x", "y", "", "")
	disabled.Enabled = false
	if _, ok := Resolve([]data.ModelMapping{disabled}, "x", "p", nil); ok {
		t.Fatal("disabled rule applied")
	}
}

func TestHidden(t *testing.T) {
	rules := []data.ModelMapping{rule(1, "vip-*", "v", "", "admin"), rule(2, "open", "o", "", "")}
	if !Hidden(rules, "vip-1", []string{"employee"}) || Hidden(rules, "vip-1", []string{"admin"}) {
		t.Fatal("group restriction")
	}
	if Hidden(rules, "open", nil) || Hidden(rules, "nomatch", nil) {
		t.Fatal("unrestricted / unmatched models stay visible")
	}
}

func TestValidateNames(t *testing.T) {
	good := [][2]string{{"gpt-4", "gpt-4o"}, {"claude-*", "claude-*"}, {"claude-*", "vendor/x"}, {"a.b_c:1", "models/gemini-1.5"},
		{"smoke-cf", "@cf/meta/llama-3.2-3b-instruct"}}
	for _, g := range good {
		if err := ValidateNames(g[0], g[1]); err != nil {
			t.Errorf("%v: %v", g, err)
		}
	}
	bad := [][2]string{{"", "x"}, {"x", ""}, {"*", "x"}, {"cl*ude", "x"}, {"claude-**", "x"}, {"a b", "x"}, {"x", "y*"},
		{"x", "a*b"}, {"-lead", "x"}, {strings.Repeat("a", 129), "x"}, {"x", "y\nz"}}
	for _, b := range bad {
		if err := ValidateNames(b[0], b[1]); err == nil {
			t.Errorf("%q -> %q must be rejected", b[0], b[1])
		}
	}
}

func TestRewriteAndEcho(t *testing.T) {
	body := []byte(`{"model":"pub","messages":[{"role":"user","content":"<hi> & \"model\":\"pub\""}],"n":1.50,"big":12345678901234567890}`)
	out, err := RewriteRequestModel(body, "up")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, `"model":"up"`) || !strings.Contains(s, "<hi> &") || !strings.Contains(s, "1.50") || !strings.Contains(s, "12345678901234567890") {
		t.Fatalf("rewrite must keep everything else intact: %s", s)
	}
	if _, err := RewriteRequestModel([]byte("not json"), "up"); err == nil {
		t.Fatal("invalid JSON must error")
	}
	cases := map[string]string{
		`{"id":"1","model":"up","choices":[]}`:                  `"model":"pub"`,
		`{"type":"message_start","message":{"model":"up"}}`:     `"model":"pub"`,
		`{"type":"response.created","response":{"model":"up"}}`: `"model":"pub"`,
	}
	for in, want := range cases {
		if got := string(EchoModel([]byte(in), "up", "pub")); !strings.Contains(got, want) || strings.Contains(got, `"up"`) {
			t.Errorf("%s -> %s", in, got)
		}
	}
	// untouched payloads stay byte-identical
	for _, in := range []string{`[DONE]`, `{"model":"other"}`, `{"text":"mentions up but not as model"}`} {
		if got := string(EchoModel([]byte(in), "up", "pub")); got != in {
			t.Errorf("%s changed to %s", in, got)
		}
	}
	if got := EchoModel([]byte(`{"model":"x"}`), "x", "x"); string(got) != `{"model":"x"}` {
		t.Fatal("same name is a no-op")
	}
}

func TestNormalizeGroups(t *testing.T) {
	if got := NormalizeGroups(" b, a ,B,,a"); got != "a,b" {
		t.Fatalf("%q", got)
	}
}
