// Package modelroute adapts settings model routes to the ai client's resolver.
package modelroute

import (
	"github.com/dynesshely/bot-harness/internal/ai"
	"github.com/dynesshely/bot-harness/internal/settings"
)

// Resolver returns a per-purpose route chain from the current settings.
// A nil/empty chain means the caller falls back to the legacy endpoint fields.
func Resolver(sm *settings.Manager) func(purpose string) []ai.Route {
	return func(purpose string) []ai.Route {
		if sm == nil {
			return nil
		}
		s := sm.Get()
		resolved := s.ResolvedModelRoutes(purpose)
		if len(resolved) == 0 {
			return nil
		}
		out := make([]ai.Route, 0, len(resolved))
		for _, r := range resolved {
			out = append(out, ai.Route{
				Provider: r.Provider, BaseURL: r.BaseURL, APIKey: r.APIKey,
				Model: r.Model, TimeoutSeconds: r.TimeoutSeconds, MaxTokens: r.MaxTokens,
			})
		}
		return out
	}
}
