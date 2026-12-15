package config

import "testing"

func TestKeyDir(t *testing.T) {
	t.Setenv("ARTEX_KEY_DIR", "/app/secrets")
	if got := KeyDir(); got != "/app/secrets" {
		t.Fatalf("KeyDir with env = %q, want /app/secrets", got)
	}

	t.Setenv("ARTEX_KEY_DIR", "  ")
	if got := KeyDir(); got != BaseDir() {
		t.Fatalf("KeyDir without env = %q, want BaseDir %q", got, BaseDir())
	}
}
