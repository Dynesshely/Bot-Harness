package settings

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

var knownModelPurposes = map[string]bool{
	ModelPurposeMain: true, ModelPurposePolish: true, ModelPurposeTranslate: true,
	ModelPurposeJoinGate: true, ModelPurposeHumanStatus: true, ModelPurposeHumanStatusVision: true,
	ModelPurposeVision: true, ModelPurposeMemoryExtract: true, ModelPurposeExpressionLearn: true,
	ModelPurposeExpressionSelect: true, ModelPurposeExpressionEmbedding: true, ModelPurposeCommitment: true, ModelPurposeProactive: true,
	ModelPurposeCompact: true,
}

func normalizeModelRouting(s *Settings) {
	if s.ModelProviders == nil {
		s.ModelProviders = []ModelProvider{}
	}
	for i := range s.ModelProviders {
		p := &s.ModelProviders[i]
		p.ID = strings.TrimSpace(p.ID)
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.APIKey = strings.TrimSpace(p.APIKey)
	}
	if s.ModelRoutes == nil {
		s.ModelRoutes = []ModelRoute{}
	}
	for i := range s.ModelRoutes {
		r := &s.ModelRoutes[i]
		r.Purpose = strings.ToLower(strings.TrimSpace(r.Purpose))
		r.Provider = strings.TrimSpace(r.Provider)
		r.Model = strings.TrimSpace(r.Model)
		for j := range r.Fallbacks {
			r.Fallbacks[j].Provider = strings.TrimSpace(r.Fallbacks[j].Provider)
			r.Fallbacks[j].Model = strings.TrimSpace(r.Fallbacks[j].Model)
		}
	}
}

func validateModelRouting(s Settings) []string {
	var problems []string
	ids := map[string]bool{}
	for i, p := range s.ModelProviders {
		if p.ID == "" {
			problems = append(problems, fmt.Sprintf("model_providers[%d].id must not be empty", i))
			continue
		}
		if ids[p.ID] {
			problems = append(problems, fmt.Sprintf("duplicate model provider id %q", p.ID))
		}
		ids[p.ID] = true
		if u, err := url.Parse(p.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, fmt.Sprintf("model_providers[%d].base_url must be an http(s) URL with host", i))
		}
		if p.TimeoutSeconds < 0 || p.TimeoutSeconds > 600 {
			problems = append(problems, fmt.Sprintf("model_providers[%d].timeout_seconds must be within [0, 600]", i))
		}
	}
	seen := map[string]bool{}
	for i, r := range s.ModelRoutes {
		if !knownModelPurposes[r.Purpose] {
			problems = append(problems, fmt.Sprintf("model_routes[%d].purpose %q is not a known purpose", i, r.Purpose))
		}
		if seen[r.Purpose] {
			problems = append(problems, fmt.Sprintf("duplicate model route purpose %q", r.Purpose))
		}
		seen[r.Purpose] = true
		if r.Provider != "" && !ids[r.Provider] {
			problems = append(problems, fmt.Sprintf("model_routes[%d].provider %q is not defined", i, r.Provider))
		}
		if r.MaxTokens < 0 || r.MaxTokens > 10_000_000 {
			problems = append(problems, fmt.Sprintf("model_routes[%d].max_tokens must be within [0, 10000000]", i))
		}
		for j, fb := range r.Fallbacks {
			if fb.Provider != "" && !ids[fb.Provider] {
				problems = append(problems, fmt.Sprintf("model_routes[%d].fallbacks[%d].provider %q is not defined", i, j, fb.Provider))
			}
			if strings.TrimSpace(fb.Model) == "" {
				problems = append(problems, fmt.Sprintf("model_routes[%d].fallbacks[%d].model must not be empty", i, j))
			}
		}
	}
	return problems
}

// applyModelProviders merges a provider patch while preserving stored API keys
// when the panel sends back a masked snapshot (api_key blank for the same id).
func applyModelProviders(dst *Settings, raw json.RawMessage) error {
	var incoming []ModelProvider
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return err
	}
	keys := map[string]string{}
	for _, p := range dst.ModelProviders {
		if p.ID != "" && p.APIKey != "" {
			keys[p.ID] = p.APIKey
		}
	}
	for i := range incoming {
		if incoming[i].APIKey == "" {
			if old := keys[strings.TrimSpace(incoming[i].ID)]; old != "" {
				incoming[i].APIKey = old
			}
		}
	}
	dst.ModelProviders = incoming
	return nil
}

// ResolvedModelRoutes returns the primary route followed by its fallbacks for
// one purpose. No entry means "use the legacy single endpoint fields".
func (s Settings) ResolvedModelRoutes(purpose string) []ResolvedModelRoute {
	purpose = strings.ToLower(strings.TrimSpace(purpose))
	for _, r := range s.ModelRoutes {
		if r.Purpose != purpose {
			continue
		}
		var out []ResolvedModelRoute
		if route, ok := s.resolveModelTarget(r.Provider, r.Model, r.MaxTokens); ok {
			out = append(out, route)
		}
		for _, fb := range r.Fallbacks {
			if route, ok := s.resolveModelTarget(fb.Provider, fb.Model, r.MaxTokens); ok {
				out = append(out, route)
			}
		}
		return out
	}
	return nil
}

func (s Settings) resolveModelTarget(providerID, model string, maxTokens int) (ResolvedModelRoute, bool) {
	route := ResolvedModelRoute{Model: strings.TrimSpace(model), MaxTokens: maxTokens}
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		if strings.TrimSpace(s.OpenAIBaseURL) == "" {
			return ResolvedModelRoute{}, false
		}
		route.Provider = "default"
		route.BaseURL = strings.TrimRight(strings.TrimSpace(s.OpenAIBaseURL), "/")
		route.APIKey = strings.TrimSpace(s.OpenAIAPIKey)
		return route, true
	}
	for _, p := range s.ModelProviders {
		if p.ID == providerID {
			if p.Disabled || strings.TrimSpace(p.BaseURL) == "" {
				return ResolvedModelRoute{}, false
			}
			route.Provider = p.ID
			route.BaseURL = p.BaseURL
			route.APIKey = p.APIKey
			route.TimeoutSeconds = p.TimeoutSeconds
			return route, true
		}
	}
	return ResolvedModelRoute{}, false
}
