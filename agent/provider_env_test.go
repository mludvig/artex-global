package agent

import "testing"

func TestAPIKeyFromEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-key")
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-key")
	for _, tc := range []struct{ provider, want string }{
		{"openai", "openai-key"},
		{"openai-responses", "openai-key"},
		{"anthropic", "anthropic-key"},
		{"", "anthropic-key"},
	} {
		if got := APIKeyFromEnv(tc.provider); got != tc.want {
			t.Errorf("APIKeyFromEnv(%q) = %q, want %q", tc.provider, got, tc.want)
		}
	}
}

func TestConfigFromKeyFallback(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-key")
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-key")

	if got := ConfigFrom("openai", "m", "", "", ""); got.APIKey != "openai-key" {
		t.Errorf("empty openai key = %q, want env key", got.APIKey)
	}
	if got := ConfigFrom("anthropic", "m", "", "", ""); got.APIKey != "anthropic-key" {
		t.Errorf("empty anthropic key = %q, want env key", got.APIKey)
	}
	if got := ConfigFrom("openai", "m", "", "typed-key", ""); got.APIKey != "typed-key" {
		t.Errorf("explicit key = %q, want typed-key", got.APIKey)
	}
}
