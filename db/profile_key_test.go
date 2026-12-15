package db

import "testing"

// A stored key survives a normal keyless update (the UI sends no key when the
// user didn't retype it) but is removed by SaveProfileClearKey, so the runtime
// can fall back to .env.
func TestSaveProfileClearKey(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer d.Close()

	id, err := d.SaveProfile(&LLMProfile{
		Name: "t-key-clear", Format: "openai", Model: "m", APIKey: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id) })

	got, err := d.ProfileByID(id)
	if err != nil || got == nil {
		t.Fatalf("ProfileByID: %v", err)
	}
	if got.APIKey != "secret" {
		t.Fatalf("stored key=%q, want secret", got.APIKey)
	}
	if hintOf(t, d, id) == "" {
		t.Fatal("stored hint is empty, want a hint")
	}

	// Empty key on a plain update keeps what is stored.
	got.APIKey = ""
	got.Model = "m2"
	if _, err := d.SaveProfile(got); err != nil {
		t.Fatal(err)
	}
	after, err := d.ProfileByID(id)
	if err != nil || after == nil {
		t.Fatalf("ProfileByID after update: %v", err)
	}
	if after.APIKey != "secret" {
		t.Fatalf("keyless update dropped the key: %q", after.APIKey)
	}

	// Explicit clear removes both value and hint.
	after.APIKey = ""
	if _, err := d.SaveProfileClearKey(after); err != nil {
		t.Fatal(err)
	}
	cleared, err := d.ProfileByID(id)
	if err != nil || cleared == nil {
		t.Fatalf("ProfileByID after clear: %v", err)
	}
	if cleared.APIKey != "" {
		t.Fatalf("after clear key=%q, want empty", cleared.APIKey)
	}
	if hintOf(t, d, id) != "" {
		t.Fatalf("after clear hint=%q, want empty", hintOf(t, d, id))
	}
}

// hintOf reads the hint from the listing projection, which is the only query
// that scans api_key_hint (ProfileByID carries api_key in that column).
func hintOf(t *testing.T, d *DB, id int64) string {
	t.Helper()
	profiles, err := d.ListProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		if p.ID == id {
			return p.APIKeyHint
		}
	}
	t.Fatalf("profile %d not in listing", id)
	return ""
}
