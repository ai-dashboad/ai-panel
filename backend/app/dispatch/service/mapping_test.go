package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

func (e *env) mapping(public, upstream, provider, groups string) {
	e.t.Helper()
	m := data.ModelMapping{PublicModel: public, UpstreamModel: upstream, ProviderCode: provider, GroupCodes: groups,
		Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := e.db.Create(&m).Error; err != nil {
		e.t.Fatal(err)
	}
}

func postRequests(m *mockupstream.Server) []mockupstream.Request {
	var out []mockupstream.Request
	for _, r := range m.Requests() {
		if r.Method == "POST" {
			out = append(out, r)
		}
	}
	return out
}

func TestModelMappingRewriteAndPublicNameEcho(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s_to_%s/stream=%v", client, up, stream), func(t *testing.T) {
					e := newEnv(t)
					mock, ts := e.upstream(mockupstream.Config{})
					e.provider("pm", ts.URL, up)
					e.model("pub-model", "pm") // the PUBLIC model owns the pricing row
					e.mapping("pub-model", "real-model-v2", "", "")

					resp := e.do(clientPath(client), buildReq(client, "pub-model", "", "mapped", stream, false), clientHeaders(client))
					body := readBody(t, resp)
					if resp.StatusCode != 200 {
						t.Fatalf("%d %s", resp.StatusCode, body)
					}
					reqs := postRequests(mock)
					if len(reqs) != 1 || reqs[0].Model != "real-model-v2" {
						t.Fatalf("upstream must receive the mapped model: %+v", reqs)
					}
					if strings.Contains(body, "real-model-v2") {
						t.Fatalf("upstream model name leaked to the client:\n%s", body)
					}
					if !strings.Contains(body, "pub-model") {
						t.Fatalf("public model name must be echoed:\n%s", body)
					}
					got := parseClient(t, client, body, stream)
					if got.Text != "echo: mapped" || !got.Done {
						t.Fatalf("%+v", got)
					}
					assertBilledOnce(t, e, mock, "pm") // billed at the public model's pricing row
					if l := e.lastLog(); l.ModelID != "pub-model" || l.UpstreamModel != "real-model-v2" {
						t.Fatalf("log: %+v", l)
					}
				})
			}
		}
	}
}

func TestModelMappingWildcardAndSpecificity(t *testing.T) {
	e := newEnv(t)
	mock, ts := e.upstream(mockupstream.Config{})
	e.provider("pw", ts.URL, protoChat)
	for _, id := range []string{"claude-a", "claude-special", "other-x"} {
		e.model(id, "pw")
	}
	e.mapping("claude-*", "vendor/claude-*", "", "")
	e.mapping("claude-special", "exact-wins", "", "")

	for _, tc := range []struct{ public, upstream string }{
		{"claude-a", "vendor/claude-a"},  // wildcard keeps the matched suffix
		{"claude-special", "exact-wins"}, // exact beats wildcard
		{"other-x", "other-x"},           // unmapped stays untouched
	} {
		mock.Reset()
		code, body := e.chat(tc.public, "w", false)
		if code != 200 {
			t.Fatalf("%s: %d %s", tc.public, code, body)
		}
		if r := postRequests(mock); len(r) != 1 || r[0].Model != tc.upstream {
			t.Fatalf("%s -> upstream saw %+v, want %s", tc.public, r, tc.upstream)
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(body), &m)
		if m["model"] != tc.public {
			t.Fatalf("client must see the public name %q, got %v", tc.public, m["model"])
		}
	}
}

func TestUnmappedModelBytesUnchanged(t *testing.T) {
	e := newEnv(t)
	mock, ts := e.upstream(mockupstream.Config{})
	e.provider("pu", ts.URL, protoChat)
	e.model("plain", "pu")
	e.mapping("something-else", "x", "", "") // a rule that does not match must change nothing
	req := buildReq(protoChat, "plain", "", "same bytes", false, false)
	resp := e.do("/v1/chat/completions", req, nil)
	readBody(t, resp)
	r := postRequests(mock)
	if len(r) != 1 || string(r[0].Body) != req {
		t.Fatalf("unmapped passthrough must forward the body byte-for-byte:\n got  %s\n want %s", r[0].Body, req)
	}
	if l := e.lastLog(); l.UpstreamModel != "" {
		t.Fatalf("upstream_model must stay empty for unmapped models: %+v", l)
	}
}

func TestModelMappingProviderRestrictionAcrossFailover(t *testing.T) {
	e := newEnv(t)
	bad, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode500})
	good, tsB := e.upstream(mockupstream.Config{})
	e.provider("pa", tsA.URL, protoChat)
	e.provider("pb", tsB.URL, protoChat)
	e.model("m-pr", "pa")
	e.failover("pa", "pb")
	e.mapping("m-pr", "pb-name", "pb", "") // only when pb serves

	code, body := e.chat("m-pr", "x", false)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if r := postRequests(bad); len(r) != 1 || r[0].Model != "m-pr" {
		t.Fatalf("pa must see the public name: %+v", r)
	}
	if r := postRequests(good); len(r) != 1 || r[0].Model != "pb-name" {
		t.Fatalf("pb must see the mapped name: %+v", r)
	}
	if strings.Contains(body, "pb-name") {
		t.Fatalf("leak: %s", body)
	}
}

func TestModelMappingGroupVisibility(t *testing.T) {
	e := newEnv(t)
	mock, ts := e.upstream(mockupstream.Config{})
	e.provider("pg", ts.URL, protoChat)
	e.model("vip-model", "pg")
	e.model("open-model", "pg")
	e.mapping("vip-model", "vip-upstream", "", "admin")
	e.db.Create(&data.User{ID: 1, Username: "u1", Email: "u1@x", PasswordHash: "x", Role: "employee", Status: 1})

	code, body := e.chat("vip-model", "x", false)
	if code != 404 || !strings.Contains(body, "model_not_found") || len(postRequests(mock)) != 0 {
		t.Fatalf("employee must not see the admin-only model: %d %s", code, body)
	}
	if code, _ := e.chat("open-model", "x", false); code != 200 {
		t.Fatal("unrestricted model must stay usable")
	}
	// /v1/models hides it as well
	resp, _ := http.Get(e.gw.URL + "/v1/models")
	list := readBody(t, resp)
	if strings.Contains(list, "vip-model") || !strings.Contains(list, "open-model") {
		t.Fatalf("model list must hide the restricted model: %s", list)
	}
	// promote the user: visible and mapped
	e.db.Model(&data.User{}).Where("id = 1").Update("role", "admin")
	mock.Reset()
	if code, body := e.chat("vip-model", "x", false); code != 200 {
		t.Fatalf("admin must be allowed: %d %s", code, body)
	}
	if r := postRequests(mock); len(r) != 1 || r[0].Model != "vip-upstream" {
		t.Fatalf("%+v", r)
	}
}

func TestMappingDoesNotAffectBillingRow(t *testing.T) {
	// a mapped upstream name that happens to exist as another priced model must not change billing
	e := newEnv(t)
	mock, ts := e.upstream(mockupstream.Config{})
	e.provider("pb2", ts.URL, protoChat)
	e.model("cheap", "pb2")
	e.db.Create(&data.Model{ModelID: "pricey", DisplayName: "pricey", ProviderCode: "pb2", ModelType: "CHAT",
		InputPrice: 1000, OutputPrice: 1000, Enabled: true})
	e.mapping("cheap", "pricey", "", "")
	if code, body := e.chat("cheap", "x", false); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	assertBilledOnce(t, e, mock, "pb2") // cost basis asserted against env.model pricing (1/2 per 1K)
}
