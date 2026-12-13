package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func saveProfileRequest(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.pgSaveProfile(rec, httptest.NewRequest(http.MethodPost, "/api/llm/profiles", strings.NewReader(body)))
	return rec
}

// A duplicated profile reuses the source's stored key via copy_api_key_from; an
// explicit api_key wins, and an unknown source is rejected.
func TestSaveProfileCopiesAPIKeyFromSource(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("test postgres not configured")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM llm_profiles WHERE name LIKE 'dup-key-test-%'`)
		pg.Close()
	})
	s := &Server{m: &Manager{pg: pg, tasks: map[string]*Task{}}}

	srcID, err := pg.SaveProfile(&db.LLMProfile{Name: "dup-key-test-src", Format: "anthropic", Model: "m", APIKey: "sk-source-1234"})
	if err != nil {
		t.Fatal(err)
	}
	created := func(body string) *db.LLMProfile {
		t.Helper()
		rec := saveProfileRequest(t, s, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		var out struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		p, err := pg.ProfileByID(out.ID)
		if err != nil || p == nil {
			t.Fatalf("load created profile: %v", err)
		}
		return p
	}

	dup := created(fmt.Sprintf(`{"name":"dup-key-test-copy","format":"anthropic","model":"m","copy_api_key_from":%d}`, srcID))
	if dup.APIKey != "sk-source-1234" || dup.ID == srcID {
		t.Fatalf("duplicate key=%q id=%d, want source key on a new id", dup.APIKey, dup.ID)
	}
	own := created(fmt.Sprintf(`{"name":"dup-key-test-own","format":"anthropic","model":"m","api_key":"sk-own-9999","copy_api_key_from":%d}`, srcID))
	if own.APIKey != "sk-own-9999" {
		t.Fatalf("explicit key overridden: %q", own.APIKey)
	}
	if rec := saveProfileRequest(t, s, `{"name":"dup-key-test-bad","format":"anthropic","model":"m","copy_api_key_from":999999999}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown source: status %d, want 400", rec.Code)
	}
}
