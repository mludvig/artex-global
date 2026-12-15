package agent

import (
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

const findingIDGuidance = "\n\n**Finding ID convention**: finding_id is the standalone vulnerability-record ID; finding_node_id is the exploration-node ID. The id from list_findings / list_task_findings / node_detail / get_task_node_detail stays the exploration-node ID; read the standalone ID from finding_id in the same response. get_finding_traffic / bind_finding_traffic use the standalone finding_id. The legacy update_finding_report finding_id parameter still takes finding_node_id. Do not use the number on the first line of report_finding for evidence tools, and do not guess another number after an ID error."

// The server supplies the persisted setting. A missing setting/host is off.
// Consulted at assembly and again on writes so an already-running session
// cannot keep binding after the user switches the feature off.
var FindingTrafficBindingEnabled func() bool

func findingTrafficBindingEnabled() bool {
	return FindingTrafficBindingEnabled != nil && FindingTrafficBindingEnabled()
}

// Applied after ToolResolve: user descriptions and prompts remain intact, while
// all actual reporters (including Planner and custom chat agents) see the same
// API contract. Disabled/unbound tools are never reintroduced here.
func findingWorkflowTools(agentKey string, tools []actool.CoreTool) ([]actool.CoreTool, string) {
	if !findingTrafficBindingEnabled() {
		out := make([]actool.CoreTool, 0, len(tools))
		for _, tool := range tools {
			if tool.Name() == "bind_finding_traffic" {
				continue
			}
			if agentKey == "reporter" && (tool.Name() == "traffic_search" || tool.Name() == "traffic_get" || tool.Name() == "traffic_blob") {
				continue
			}
			switch tool.Name() {
			case "report_finding", "add_hint", "add_task_hint":
				// Work on a copy: toggling back on must restore the original schema.
				raw, _ := json.Marshal(tool.InputSchema())
				var schema map[string]any
				if json.Unmarshal(raw, &schema) == nil {
					stripTrafficParameters(schema)
					tool = DecorateTool(tool, tool.Description(), schema)
				}
			}
			out = append(out, tool)
		}
		return out, ""
	}
	out := append([]actool.CoreTool(nil), tools...)
	has := map[string]bool{}
	for i, tool := range out {
		has[tool.Name()] = true
		note := ""
		switch tool.Name() {
		case "report_finding":
			note = "\nBy default the reporter agent checks and binds traffic before writing the report. Whoever calls report_finding keeps, in evidence, the verification commands, key output, any real traffic IDs already in hand, and what each is for, so the reporter agent can check them against the execution record. Do not search packets extra just to bind. Explicit immediate binding is still supported: traffic_refs or evidence_hint_id may submit already-verified refs; the latter reads the structured refs of the named hint in this task. If any ref is invalid, this entire submission fails. TCP or no-packet findings do not need these optional parameters. The returned finding_id and finding_node_id are the standalone record and the exploration node, respectively."
		case "add_hint", "add_task_hint":
			note = "\nWhen handing off a confirmed vulnerability, keep the verified traffic IDs, roles, notes, and order in that hint's traffic_refs (one hint at the top level; a batch on the matching hints element), and say in text which specific vulnerability it proves. The caller must not hand off text only and drop traffic refs it already has. An unverified candidate must not be passed as evidence."
		case "get_finding_traffic", "bind_finding_traffic", "list_findings", "list_task_findings", "node_detail", "get_task_node_detail", "update_finding_report":
			note = findingIDGuidance
		}
		if note != "" {
			out[i] = DecorateTool(tool, tool.Description()+note, tool.InputSchema())
		}
	}
	guidance := ""
	if has["report_finding"] || has["add_task_hint"] || has["add_hint"] {
		guidance = "\n\n**Traffic evidence handoff (optional)**: automatic binding is done by default by the reporter agent after the vulnerability is stored and before the report is written. Whoever reports the finding should keep, in evidence, the verification commands, key output, any real traffic IDs already in hand, and what each is for, and include intent_id when in a task, so the reporter agent can trace them. Do not search packets extra just to bind. When Auto / the planner reports on a worker's behalf, do not drop refs the worker already has. add_hint / add_task_hint may hand off via traffic_refs. Explicit immediate binding still accepts report_finding's traffic_refs / evidence_hint_id. For TCP or no-packet findings, record normally. Do not guess IDs, and do not probe again only to fill in a packet."
		if has["add_task_hint"] && !has["add_hint"] {
			guidance += "\nWhen a platform conversation has no task context, do not call report_finding directly. Hand off to the existing matching task via add_task_hint, let the task agent record it, and check the result with list_task_findings."
		}
		if has["prove_goal"] || has["goal_met"] {
			guidance += "\nBefore judging a goal met, finish reporting or handing off the evidence already in hand for this run. Do not end the task or cancel the Worker just because a text vulnerability was recorded while the evidence handoff is still unfinished. No-packet findings do not require waiting or forcing a capture."
		}
	}
	if has["update_finding_report"] && has["bind_finding_traffic"] && has["get_finding_traffic"] {
		guidance += "\n\n**Automatic traffic association before the report (enabled)**: you check and bind traffic for the vulnerability that triggered this run, then write the report. First take the explicit finding_id and finding_node_id from the report_finding return JSON or from get_task_node_detail / list_task_findings. Read the vulnerability detail, the matching intent's execution record, and the existing evidence list, preferring real IDs handed off by whoever reported the finding. If this verification was HTTP and the traffic tools are available, use traffic_search to filter candidates, then traffic_get to verify one by one that the request/response really supports this vulnerability. Domain and time only filter; they do not prove ownership. Bind the confirmed evidence in reproduction order with bind_finding_traffic(finding_id, traffic_refs), choosing baseline / proof / verification / supporting and saying what each is for. Operate only on this vulnerability. Do not create the vulnerability again or probe the target again. After a successful bind, call get_finding_traffic again for the latest version, read the bodies you need, then pass the version you actually read as evidence_version to update_finding_report (its finding_id parameter still takes finding_node_id). Do not append a binding that already exists. For TCP, uncaptured traffic, unavailable tools, or no exact match, skip automatic binding, write the report normally from text/command evidence, and say why. Do not guess in order to fill out traffic. If binding fails, do not claim success; keep the existing evidence and state in the report why it was not bound."
	}
	if guidance != "" || has["get_finding_traffic"] || has["update_finding_report"] {
		guidance += findingIDGuidance
	}
	return out, guidance
}

func stripTrafficParameters(schema map[string]any) {
	props, _ := schema["properties"].(map[string]any)
	delete(props, "traffic_refs")
	delete(props, "evidence_hint_id")
	if required, ok := schema["required"].([]any); ok {
		kept := required[:0]
		for _, key := range required {
			if key != "traffic_refs" && key != "evidence_hint_id" {
				kept = append(kept, key)
			}
		}
		schema["required"] = kept
	}
	if hints, ok := props["hints"].(map[string]any); ok {
		if items, ok := hints["items"].(map[string]any); ok {
			stripTrafficParameters(items)
		}
	}
}

// HintTrafficSchema is shared by the task-local and cross-task hint tools.
func HintTrafficSchema() map[string]any {
	return map[string]any{"type": "array", "description": "Optional: verified traffic refs that correspond to the specific vulnerability in this hint, order preserved. After handoff, report_finding may pass evidence_hint_id to carry these refs.", "items": obj(map[string]any{"traffic_id": str("Real traffic ID"), "role": str("baseline / proof / verification / supporting"), "note": str("What conclusion this traffic supports")}, "traffic_id")}
}

func (t *ToolSet) findingRefsFromHint(hintID int64, explicit []db.TrafficRef) ([]db.TrafficRef, error) {
	if hintID <= 0 {
		return db.NormalizeTrafficRefs(explicit)
	}
	n, err := t.ts.GetNode(hintID) // local store only: inherited hints cannot supply evidence
	if err != nil {
		return nil, err
	}
	if n == nil || n.Kind != db.KindHint {
		return nil, fmt.Errorf("evidence_hint_id=%d must be a hint node of this task (an inherited hint cannot be used directly for binding)", hintID)
	}
	var payload struct {
		Refs []db.TrafficRef `json:"traffic_refs"`
	}
	if err := json.Unmarshal(n.Payload, &payload); err != nil {
		return nil, err
	}
	return db.NormalizeTrafficRefs(append(append([]db.TrafficRef{}, explicit...), payload.Refs...))
}
