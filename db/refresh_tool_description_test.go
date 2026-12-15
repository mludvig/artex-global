package db

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// TestRefreshToolDescription pins the translated-tool-description migration: the
// description of a system tool is replaced while its schema, bindings and enabled
// flag survive (later migrations extend seeded schemas), and a custom tool is never
// touched.
func TestRefreshToolDescription(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer d.Close()

	suffix := fmt.Sprint(time.Now().UnixNano())
	key := "t_tool_tr_" + suffix
	agents, _ := json.Marshal([]string{"worker"})
	if err := d.SeedTool(key, "legacy description", json.RawMessage(`{"type":"object","properties":{"a":{}}}`), agents); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tools WHERE key=$1`, key) })

	const translated = "translated description"
	if err := d.RefreshToolDescription(key, translated); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetTool(key)
	if err != nil || got == nil {
		t.Fatalf("load tool: %v", err)
	}
	if got.Description != translated {
		t.Fatalf("want the translated description, got %q", got.Description)
	}
	if string(got.Schema) == "" || string(got.Schema) == "{}" {
		t.Fatalf("schema must be preserved, got %q", got.Schema)
	}
	if !got.Enabled || len(got.Agents) != 1 || got.Agents[0] != "worker" {
		t.Fatalf("bindings/enabled must be preserved, got enabled=%v agents=%v", got.Enabled, got.Agents)
	}

	// A custom (system=false) tool must not be rewritten.
	custom := "t_tool_tr_custom_" + suffix
	if err := d.CreateCustomTool(&Tool{Key: custom, Description: "custom description", Agents: []string{"worker"}, Kind: "command"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tools WHERE key=$1`, custom) })
	if err := d.RefreshToolDescription(custom, translated); err != nil {
		t.Fatal(err)
	}
	c, _ := d.GetTool(custom)
	if c.Description != "custom description" {
		t.Fatalf("custom tool description must be untouched, got %q", c.Description)
	}
}
