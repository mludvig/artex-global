package server

import (
	"errors"
	"log"
	"net/http"
)

const maxTaskSettingsRequestSize = 4 << 10

// User-facing errors (Korean source text, translated via errCatalog).
const (
	errTaskSettingsInvalid  = "timeout_seconds 와 plan_heartbeat_seconds 는 0 이상이어야 합니다"
	errTaskSettingsSettling = "작업이 이미 시간 초과 마무리 중이라 설정을 변경할 수 없습니다"
)

// updateTaskSettings edits a live task's run settings. All three are safe to change
// while the task runs, so no pause is required:
//   - timeout_seconds: the deadline is recomputed from the original first run; the
//     deadline coordinator re-reads it at least every deadlineMaxSleep. Refused
//     once timeout settlement has started, because that sequence cannot be undone.
//   - plan_heartbeat_seconds: read when the planner re-arms its heartbeat timer.
//   - coverage_enabled: read at the start of each planner/worker run.
//
// resume=true additionally revives a task in the "timeout" state through the same
// admission path as adding a goal; its clock restarts with the new full timeout.
// Name, category and the LLM chain keep their own endpoints.
func (s *Server) updateTaskSettings(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTaskSettingsRequestSize)
	var req struct {
		TimeoutSeconds       int  `json:"timeout_seconds"`
		PlanHeartbeatSeconds int  `json:"plan_heartbeat_seconds"`
		CoverageEnabled      bool `json:"coverage_enabled"`
		Resume               bool `json:"resume"`
	}
	if err := decode(r, &req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, errTaskMetaRequestTooLarge)
		} else {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	if req.TimeoutSeconds < 0 || req.PlanHeartbeatSeconds < 0 {
		writeErr(w, http.StatusBadRequest, errTaskSettingsInvalid)
		return
	}
	if s.engine.isSettling(t.ID) {
		writeErr(w, http.StatusConflict, errTaskSettingsSettling)
		return
	}
	if _, err := s.m.UpdateTaskRunSettings(t.ID, req.TimeoutSeconds, req.PlanHeartbeatSeconds, req.CoverageEnabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	lifecycle := t.lifecycleSnapshot()
	s.engine.applyTimeoutChange(t.ID, lifecycle.DeadlineAt)
	if lifecycle.TimeoutSeconds > 0 && s.engine.Started(t.ID) && !isTerminalStatus(lifecycle.Status) {
		// A task created without a timeout has no coordinator yet (idempotent otherwise).
		s.engine.startDeadlineCoordinator(s.ctx, t)
	}
	log.Printf("[task] #%s settings updated: timeout=%ds heartbeat=%ds coverage=%v",
		t.ID, lifecycle.TimeoutSeconds, lifecycle.PlanHeartbeatSeconds, lifecycle.CoverageEnabled)
	if req.Resume && lifecycle.Status == "timeout" {
		if _, err := s.admitTask(t, "resume"); err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, taskDTO(t, s.resolvedTaskStatus(t)))
}
