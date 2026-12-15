package db

import (
	"fmt"
	"testing"
	"time"
)

// TestSavePromptIfUnchangedFromFirstVersion pins the translated-prompt migration:
// an agent whose current prompt is still the first seeded version gets the new
// default appended (history kept), while one with any edit is left alone. Running
// it a second time changes nothing.
func TestSavePromptIfUnchangedFromFirstVersion(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer d.Close()

	const seeded, newDefault = "seeded prompt (pre-translation)", "translated default"
	suffix := fmt.Sprint(time.Now().UnixNano())
	same, err := d.CreateAgent("t_prompt_tr_same_"+suffix, "same", "")
	if err != nil {
		t.Fatal(err)
	}
	edited, err := d.CreateAgent("t_prompt_tr_edited_"+suffix, "edited", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.DeleteAgent(same.Key)
		_ = d.DeleteAgent(edited.Key)
	})
	if _, err := d.SavePrompt(same.ID, seeded, "seed", "system"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SavePrompt(edited.ID, seeded, "seed", "system"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SavePrompt(edited.ID, seeded+" + my edit", "edit", "me"); err != nil {
		t.Fatal(err)
	}

	changed, err := d.SavePromptIfUnchangedFromFirstVersion(same.ID, newDefault, "translated", "system")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("an unedited seeded prompt must be replaced with the translated default")
	}
	if got, _ := d.CurrentPrompt(same.ID); got != newDefault {
		t.Fatalf("want the translated default, got %q", got)
	}
	if vers, _ := d.ListPromptVersions(same.ID); len(vers) != 2 {
		t.Fatalf("the seeded version must stay in history: want 2 versions, got %d", len(vers))
	}

	changed, err = d.SavePromptIfUnchangedFromFirstVersion(edited.ID, newDefault, "translated", "system")
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("an edited prompt must be left alone")
	}
	if got, _ := d.CurrentPrompt(edited.ID); got != seeded+" + my edit" {
		t.Fatalf("edited prompt must be kept, got %q", got)
	}

	if changed, _ := d.SavePromptIfUnchangedFromFirstVersion(same.ID, newDefault, "translated", "system"); changed {
		t.Fatal("second run must be a no-op")
	}
}
