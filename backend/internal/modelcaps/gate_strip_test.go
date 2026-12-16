package modelcaps

import "testing"

func TestGateRejectsVision(t *testing.T) {
	r := Gate(RequestNeeds{Vision: true}, Cap{Features: []string{"function_calling"}}, nil)
	if r.OK || r.Feature != FeatureVision {
		t.Fatalf("%+v", r)
	}
}

func TestGateSoftWhenUnknown(t *testing.T) {
	r := Gate(RequestNeeds{Tools: true}, Cap{}, nil)
	if !r.OK {
		t.Fatal(r)
	}
}

func TestStripDropsUnknown(t *testing.T) {
	raw := map[string]any{"model": "m", "messages": []any{}, "logit_bias": 1, "foo": 2}
	out, dropped := Strip(raw, Cap{}, []string{"temperature"})
	if out["model"] == nil || out["foo"] != nil || out["logit_bias"] != nil {
		t.Fatalf("out=%v dropped=%v", out, dropped)
	}
	if len(dropped) != 2 {
		t.Fatalf("dropped=%v", dropped)
	}
}

func TestStripNoopWhenEmptyAllow(t *testing.T) {
	raw := map[string]any{"model": "m", "foo": 1}
	out, dropped := Strip(raw, Cap{}, nil)
	if len(dropped) != 0 || out["foo"] == nil {
		t.Fatalf("out=%v dropped=%v", out, dropped)
	}
}

func TestContextFailClosed(t *testing.T) {
	ok, _ := ContextCheck(ContextPolicyFailClosed, Cap{MaxIn: 100}, 200)
	if ok {
		t.Fatal("want reject")
	}
	ok, _ = ContextCheck(ContextPolicySoft, Cap{MaxIn: 100}, 200)
	if !ok {
		t.Fatal("soft should allow")
	}
}

func TestDetectNeeds(t *testing.T) {
	n := DetectNeeds(map[string]any{
		"tools":           []any{map[string]any{"type": "function"}},
		"response_format": map[string]any{"type": "json_object"},
		"messages": []any{map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"type": "image_url", "image_url": map[string]any{"url": "x"}}},
		}},
	})
	if !n.Tools || !n.JSON || !n.Vision {
		t.Fatalf("%+v", n)
	}
}
