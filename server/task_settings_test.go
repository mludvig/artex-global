package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func putTaskSettings(s *Server, taskID, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/tasks/"+taskID+"/settings", strings.NewReader(body))
	req.SetPathValue("id", taskID)
	s.updateTaskSettings(rec, req)
	return rec
}

func newSettingsTestTask(t *testing.T, timeout int) (*Server, *Task) {
	t.Helper()
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	task, err := m.CreateTask("settings edit", "edit run settings", nil, timeout, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = m.DeleteTask(task.ID, DeleteTaskOptions{})
		m.Close()
	})
	return newAdmissionTestServer(m, nil), task
}

// Extending the timeout of a running task moves its deadline relative to the
// original first run (not "now"), on the live handle, in the DB and in the
// engine's deadline cache; heartbeat and coverage are persisted as well.
func TestUpdateTaskSettingsRecomputesDeadline(t *testing.T) {
	s, task := newSettingsTestTask(t, 120)
	if _, err := s.m.StampTaskFirstRun(task.ID); err != nil {
		t.Fatal(err)
	}
	firstRun := task.lifecycleSnapshot().FirstRunAt
	s.engine.deadline.Store(task.ID, task.lifecycleSnapshot().DeadlineAt)

	rec := putTaskSettings(s, task.ID, `{"timeout_seconds":7200,"plan_heartbeat_seconds":900,"coverage_enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var dto TaskDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	if dto.TimeoutSeconds != 7200 || dto.PlanHeartbeatSeconds != 900 || dto.CoverageEnabled {
		t.Fatalf("dto not updated: %+v", dto)
	}
	if diff := dto.DeadlineUnix - (firstRun + 7200); diff < -1 || diff > 1 {
		t.Fatalf("deadline %d, want first_run %d + 7200", dto.DeadlineUnix, firstRun)
	}
	if v, _ := s.engine.deadline.Load(task.ID); v != dto.DeadlineUnix {
		t.Fatalf("engine deadline cache %v, want %d", v, dto.DeadlineUnix)
	}
	stored, err := s.m.pg.GetTask(mustTaskID(t, task.ID))
	if err != nil {
		t.Fatal(err)
	}
	if stored.TimeoutSeconds != 7200 || stored.PlanHeartbeatSeconds != 900 || stored.CoverageEnabled || stored.DeadlineAt == nil {
		t.Fatalf("persisted settings mismatch: %+v", stored)
	}

	// Removing the timeout clears the deadline everywhere.
	if rec := putTaskSettings(s, task.ID, `{"timeout_seconds":0,"plan_heartbeat_seconds":900,"coverage_enabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if dl := task.lifecycleSnapshot().DeadlineAt; dl != 0 {
		t.Fatalf("deadline not cleared: %d", dl)
	}
	if _, ok := s.engine.deadline.Load(task.ID); ok {
		t.Fatal("engine deadline cache not cleared")
	}
}

func TestUpdateTaskSettingsRejectsInvalidAndSettling(t *testing.T) {
	s, task := newSettingsTestTask(t, 120)
	if rec := putTaskSettings(s, task.ID, `{"timeout_seconds":-1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative timeout: status %d", rec.Code)
	}
	if rec := putTaskSettings(s, "999999999", `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown task: status %d", rec.Code)
	}
	s.engine.settling.Store(task.ID, true)
	if rec := putTaskSettings(s, task.ID, `{"timeout_seconds":600}`); rec.Code != http.StatusConflict {
		t.Fatalf("settling task: status %d", rec.Code)
	}
	if got := task.lifecycleSnapshot().TimeoutSeconds; got != 120 {
		t.Fatalf("settling task timeout changed to %d", got)
	}
}

// resume=true revives a timed-out task with a fresh clock for the new timeout.
func TestUpdateTaskSettingsResumesTimedOutTask(t *testing.T) {
	s, task := newSettingsTestTask(t, 120)
	defer restoreConcurrencySetting(t, s.m)()
	if err := s.m.SetConcurrency(false, defaultConcurrencyLimit); err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.StampTaskFirstRun(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.m.SetTaskStatus(task.ID, "timeout"); err != nil {
		t.Fatal(err)
	}
	rec := putTaskSettings(s, task.ID, `{"timeout_seconds":3600,"plan_heartbeat_seconds":600,"coverage_enabled":true,"resume":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	state := task.lifecycleSnapshot()
	if state.Status != "running" || state.TimeoutSeconds != 3600 || state.FirstRunAt != 0 || state.DeadlineAt != 0 {
		t.Fatalf("timed-out task not revived with a fresh clock: %+v", state)
	}
}
