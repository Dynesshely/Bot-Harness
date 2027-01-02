package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestModelRoutingResolvesPrimaryAndFallback(t *testing.T) {
	s := Defaults()
	s.OpenAIBaseURL = "https://legacy.example/v1"
	s.OpenAIAPIKey = "legacy-key"
	s.Model = "legacy-model"
	s.ModelProviders = []ModelProvider{
		{ID: "cheap", BaseURL: "https://cheap.example/v1", APIKey: "cheap-key", TimeoutSeconds: 30},
		{ID: "strong", BaseURL: "https://strong.example/v1", APIKey: "strong-key"},
	}
	s.ModelRoutes = []ModelRoute{{
		Purpose: ModelPurposeMain, Provider: "cheap", Model: "cheap-model", MaxTokens: 512,
		Fallbacks: []ModelFallback{{Provider: "strong", Model: "strong-model"}, {Provider: "", Model: "legacy-model"}},
	}}
	normalizeModelRouting(&s)
	if err := Validate(&s); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	routes := s.ResolvedModelRoutes(ModelPurposeMain)
	if len(routes) != 3 {
		t.Fatalf("routes = %#v", routes)
	}
	if routes[0].Provider != "cheap" || routes[0].Model != "cheap-model" || routes[0].TimeoutSeconds != 30 || routes[0].MaxTokens != 512 {
		t.Fatalf("primary = %#v", routes[0])
	}
	if routes[1].Provider != "strong" || routes[1].BaseURL != "https://strong.example/v1" {
		t.Fatalf("fallback = %#v", routes[1])
	}
	if routes[2].BaseURL != "https://legacy.example/v1" || routes[2].APIKey != "legacy-key" {
		t.Fatalf("legacy fallback = %#v", routes[2])
	}
	if s.ResolvedModelRoutes(ModelPurposePolish) != nil {
		t.Fatal("unconfigured purpose should return nil (legacy path)")
	}
}

func TestMaskSecretsHidesProviderKeysWithoutMutating(t *testing.T) {
	s := Defaults()
	s.ModelProviders = []ModelProvider{{ID: "p", BaseURL: "https://p.example/v1", APIKey: "secret"}}
	masked := MaskSecrets(s)
	if masked.ModelProviders[0].APIKey != "" {
		t.Fatalf("provider key leaked: %#v", masked.ModelProviders)
	}
	if s.ModelProviders[0].APIKey != "secret" {
		t.Fatal("MaskSecrets mutated the source secret")
	}
}

func TestApplyModelProvidersPreservesMaskedAPIKey(t *testing.T) {
	s := Defaults()
	s.ModelProviders = []ModelProvider{{ID: "p", BaseURL: "https://p.example/v1", APIKey: "secret"}}
	raw := json.RawMessage(`[{"id":"p","base_url":"https://p2.example/v1","api_key":""}]`)
	if err := applyModelProviders(&s, raw); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if s.ModelProviders[0].APIKey != "secret" || s.ModelProviders[0].BaseURL != "https://p2.example/v1" {
		t.Fatalf("provider = %#v", s.ModelProviders[0])
	}
}

func TestValidatorRejectsUnknownProvider(t *testing.T) {
	s := Defaults()
	s.ModelProviders = []ModelProvider{{ID: "p", BaseURL: "https://p.example/v1"}}
	s.ModelRoutes = []ModelRoute{{Purpose: ModelPurposeMain, Provider: "missing", Model: "m"}}
	if problems := validateModelRouting(s); len(problems) == 0 || !strings.Contains(problems[0], "missing") {
		t.Fatalf("problems = %v", problems)
	}
}
