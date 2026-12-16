package modelcaps

import "testing"

func TestLookupGroqQwen(t *testing.T) {
	c, ok := Lookup("groq", "qwen/qwen3.8-27b")
	if !ok {
		t.Fatal("expected hit for groq + qwen/qwen3.8-27b")
	}
	if c.MaxOut != 16384 {
		t.Fatalf("MaxOut=%d want 16384", c.MaxOut)
	}
	if c.MaxIn != 131072 {
		t.Fatalf("MaxIn=%d want 131072", c.MaxIn)
	}
}

func TestLookupPrefixedKey(t *testing.T) {
	c, ok := Lookup("groq", "groq/qwen/qwen3.8-27b")
	if !ok || c.MaxOut != 16384 {
		t.Fatalf("prefixed lookup: ok=%v cap=%+v", ok, c)
	}
}

func TestFitClampsPublicHighToUpstreamOut(t *testing.T) {
	got, changed := Fit(Budget{
		Requested: 64000, CatalogMax: 64000,
		ProviderCode: "groq", UpstreamModel: "qwen/qwen3.8-27b",
	})
	if !changed || got != 16384 {
		t.Fatalf("got=%d changed=%v want 16384/true", got, changed)
	}
}

func TestFitWithinLimitUnchanged(t *testing.T) {
	got, changed := Fit(Budget{
		Requested: 1024, CatalogMax: 64000,
		ProviderCode: "groq", UpstreamModel: "qwen/qwen3.8-27b",
	})
	if changed || got != 1024 {
		t.Fatalf("got=%d changed=%v", got, changed)
	}
}

func TestFitUnknownFallsBackToProvider(t *testing.T) {
	got, changed := Fit(Budget{
		Requested: 64000, CatalogMax: 128000,
		ProviderCode: "groq", UpstreamModel: "totally-unknown-model-xyz",
	})
	if !changed || got != 16384 {
		t.Fatalf("provider fallback: got=%d changed=%v", got, changed)
	}
}

func TestFitUnknownProviderNoClamp(t *testing.T) {
	got, changed := Fit(Budget{
		Requested: 64000, CatalogMax: 0,
		ProviderCode: "some-custom", UpstreamModel: "no-such-model",
	})
	if changed || got != 64000 {
		t.Fatalf("want passthrough, got=%d changed=%v", got, changed)
	}
}

func TestFitRemainingContext(t *testing.T) {
	// Shared small window: output must leave room for the prompt + pad.
	got, changed := fit(2000, 0, Cap{MaxOut: 4096, MaxIn: 4096}, 0, 3000)
	if !changed {
		t.Fatal("expected remaining-context clamp")
	}
	// remain = 4096 - 3000 - max(300,16) = 4096 - 3000 - 300 = 796
	if got != 796 {
		t.Fatalf("got=%d want 796", got)
	}
}

func TestFitPromptAlreadyFullKeepsOutCap(t *testing.T) {
	// Prompt fills the window; do not go negative — MaxOut still binds.
	got, changed := fit(8000, 0, Cap{MaxOut: 4096, MaxIn: 4096}, 0, 5000)
	if !changed || got != 4096 {
		t.Fatalf("got=%d changed=%v want 4096/true", got, changed)
	}
}

func TestFitLargeContextDoesNotOverrideOutCap(t *testing.T) {
	got, changed := fit(64000, 64000, Cap{MaxOut: 16384, MaxIn: 131072}, 0, 1000)
	if !changed || got != 16384 {
		t.Fatalf("got=%d changed=%v", got, changed)
	}
}

func TestSourceRef(t *testing.T) {
	if SourceRef() == "" {
		t.Fatal("empty SourceRef")
	}
}

func TestResolveDelegatesToFit(t *testing.T) {
	got, changed := Resolve("groq", 64000, "qwen/qwen3.8-27b", 64000)
	if !changed || got != 16384 {
		t.Fatalf("got=%d changed=%v", got, changed)
	}
}
