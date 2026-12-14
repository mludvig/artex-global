package db

import (
	"fmt"
	"testing"
	"time"
)

// TestReplaceUnchangedPromptAndClearLegacyWrapups pins the startup migration of
// retired fixed-language prompts: only byte-identical stored copies are replaced,
// edited ones are kept, and running it twice changes nothing more.
func TestReplaceUnchangedPromptAndClearLegacyWrapups(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer d.Close()

	const legacy, edited, current = "legacy prompt (answer in Chinese)", "legacy prompt (answer in Chinese) + my edit", "current prompt"
	suffix := fmt.Sprint(time.Now().UnixNano())
	same, err := d.CreateAgent("t_legacy_same_"+suffix, "same", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := d.CreateAgent("t_legacy_edited_"+suffix, "edited", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.DeleteAgent(same.Key)
		_ = d.DeleteAgent(other.Key)
	})
	if _, err := d.SavePrompt(same.ID, legacy, "seed", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SavePrompt(other.ID, edited, "seed", "test"); err != nil {
		t.Fatal(err)
	}

	n, err := d.ReplaceUnchangedPrompt(legacy, current, "upgrade")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 agent upgraded, got %d", n)
	}
	if got, _ := d.CurrentPrompt(same.ID); got != current {
		t.Fatalf("unedited legacy prompt must be replaced, got %q", got)
	}
	if got, _ := d.CurrentPrompt(other.ID); got != edited {
		t.Fatalf("edited prompt must be kept, got %q", got)
	}
	if vers, _ := d.ListPromptVersions(same.ID); len(vers) != 2 {
		t.Fatalf("the legacy version must stay in history: want 2 versions, got %d", len(vers))
	}
	if n, _ := d.ReplaceUnchangedPrompt(legacy, current, "upgrade"); n != 0 {
		t.Fatalf("second run must be a no-op, upgraded %d", n)
	}

	const legacyWrap = "legacy wrap-up (summarize in Korean)"
	if err := d.SetAgentWrapupPrompt(same.Key, legacyWrap); err != nil {
		t.Fatal(err)
	}
	if err := d.SetAgentTaskTimeoutWrapup(same.Key, legacyWrap, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetAgentWrapupPrompt(other.Key, legacyWrap+" + my edit"); err != nil {
		t.Fatal(err)
	}
	cleared, err := d.ClearLegacyWrapupPrompts([]string{legacyWrap})
	if err != nil {
		t.Fatal(err)
	}
	if cleared != 2 {
		t.Fatalf("want 2 wrap-up columns cleared, got %d", cleared)
	}
	a, _ := d.GetAgentByKey(same.Key)
	if a.WrapupPrompt != "" || a.TaskTimeoutWrapupPrompt != "" {
		t.Fatalf("legacy wrap-ups must be reset to default, got %q / %q", a.WrapupPrompt, a.TaskTimeoutWrapupPrompt)
	}
	b, _ := d.GetAgentByKey(other.Key)
	if b.WrapupPrompt != legacyWrap+" + my edit" {
		t.Fatalf("edited wrap-up must be kept, got %q", b.WrapupPrompt)
	}
}
