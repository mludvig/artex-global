package agent

import (
	"strings"
	"testing"
	"unicode"
)

// The wrap-up / settlement constants are injected when a run or task hits its step
// or time budget, and they directly instruct the final summary the user sees. They
// must (1) be English with no Chinese or Korean left, (2) name no fixed answer
// language, because the appended langDirective chooses it, and (3) keep the tool
// names and the "one sentence of plain text" instruction.
//
// The DB seed leaves wrapup_prompt / task_timeout_wrapup_prompt empty, and an empty
// value falls back to these constants, so they are the only source of wrap-up text.
func TestWrapupPromptsEnglishAndLanguageNeutral(t *testing.T) {
	all := map[string]string{
		"settleWrapUpPrompt":        settleWrapUpPrompt,
		"plannerWrapUpDefault":      plannerWrapUpDefault,
		"mainAgentWrapUpDefault":    mainAgentWrapUpDefault,
		"genericWrapUpDefault":      genericWrapUpDefault,
		"workerTaskTimeoutDefault":  workerTaskTimeoutDefault,
		"plannerTaskTimeoutDefault": plannerTaskTimeoutDefault,
	}

	for name, p := range all {
		for _, r := range p {
			if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) {
				t.Errorf("%s: contains non-English script %q: %q", name, r, p)
				break
			}
		}
		for _, lang := range []string{"Korean", "Chinese", "English", "Spanish", "Japanese"} {
			if strings.Contains(p, lang) {
				t.Errorf("%s: must not name a fixed answer language (%q); langDirective sets it", name, lang)
			}
		}
	}

	// Tool names are identifiers and stay as-is. The worker variants (per-run and
	// task-timeout) keep record_fact for conclusions, report_finding for
	// vulnerabilities, and the final one-sentence plain-text summary.
	mustContain := func(name, p string, subs ...string) {
		for _, s := range subs {
			if !strings.Contains(p, s) {
				t.Errorf("%s: instruction %q must be kept but is missing", name, s)
			}
		}
	}
	mustContain("settleWrapUpPrompt", settleWrapUpPrompt,
		"insert_assets", "record_fact", "report_finding", "one sentence", "plain text")
	mustContain("workerTaskTimeoutDefault", workerTaskTimeoutDefault,
		"insert_assets", "record_fact", "report_finding", "one sentence", "plain text")
	mustContain("genericWrapUpDefault", genericWrapUpDefault, "one sentence", "plain text")
	mustContain("mainAgentWrapUpDefault", mainAgentWrapUpDefault, "one sentence", "plain text")
	// The planner emits no summary (it judges and ends) and keeps the intent, goal and todo tools.
	mustContain("plannerWrapUpDefault", plannerWrapUpDefault, "add_intent", "prove_goal", "TodoWrite")
	mustContain("plannerTaskTimeoutDefault", plannerTaskTimeoutDefault, "prove_goal")
}

// TestWrapupLangAppendedForEveryLanguage pins that the output-language directive is
// appended to wrap-up prompts for every display language, ko included: the wrap-up
// text names no language, so without the tail ko would get no language instruction.
func TestWrapupLangAppendedForEveryLanguage(t *testing.T) {
	t.Cleanup(func() { OutputLanguage = nil })
	for _, code := range SupportedOutputLangs {
		OutputLanguage = func() string { return code }
		got := withWrapupLang(genericWrapUpDefault)
		if got != genericWrapUpDefault+langDirective(code) {
			t.Errorf("%s: wrap-up prompt must end with the language directive, got %q", code, got)
		}
	}
	if withWrapupLang("  ") != "  " {
		t.Error("an empty wrap-up prompt must stay empty")
	}
}

// The current defaults must not be listed as legacy texts, or the startup migration
// would keep resetting them.
func TestLegacyWrapupsAreNotCurrentDefaults(t *testing.T) {
	current := []string{settleWrapUpPrompt, plannerWrapUpDefault, mainAgentWrapUpDefault,
		genericWrapUpDefault, workerTaskTimeoutDefault, plannerTaskTimeoutDefault}
	for _, l := range LegacyWrapupDefaults {
		for _, c := range current {
			if l == c {
				t.Fatalf("legacy wrap-up text equals a current default: %q", l)
			}
		}
	}
	if len(LegacyWrapupDefaults) != len(current) {
		t.Fatalf("expected %d legacy wrap-up texts, got %d", len(current), len(LegacyWrapupDefaults))
	}
}

// per-run 과 task-timeout 은 의미가 달라야 한다(특히 planner): per-run 은 "이번 라운드만
// 끝난다"이고 task-timeout 은 "작업 전체가 끝난다"이다. 상수 매핑이 바뀌어 섞이면 안 된다.
func TestWrapupDefaultsRouting(t *testing.T) {
	if WrapupDefault("worker") != settleWrapUpPrompt {
		t.Error("worker per-run 기본값이 settleWrapUpPrompt 가 아니다")
	}
	if WrapupDefault("planner") != plannerWrapUpDefault {
		t.Error("planner per-run 기본값이 plannerWrapUpDefault 가 아니다")
	}
	if WrapupDefault("mainagent") != mainAgentWrapUpDefault {
		t.Error("mainagent per-run 기본값이 mainAgentWrapUpDefault 가 아니다")
	}
	// 미등록 키(커스텀 에이전트)는 generic 으로 떨어진다.
	if WrapupDefault("unknown-agent") != genericWrapUpDefault {
		t.Error("미등록 키가 genericWrapUpDefault 로 떨어지지 않는다")
	}
	// task-timeout 은 worker/planner 에만 있고, 그 외는 빈 문자열(호출부가 per-run 으로 회귀).
	if TaskTimeoutWrapupDefault("worker") != workerTaskTimeoutDefault {
		t.Error("worker task-timeout 기본값이 workerTaskTimeoutDefault 가 아니다")
	}
	if TaskTimeoutWrapupDefault("planner") != plannerTaskTimeoutDefault {
		t.Error("planner task-timeout 기본값이 plannerTaskTimeoutDefault 가 아니다")
	}
	if TaskTimeoutWrapupDefault("mainagent") != "" {
		t.Error("mainagent 은 task-timeout 문구가 없어야 한다(빈 문자열)")
	}
	// per-run 과 task-timeout 문구가 동일하면 의미 구분이 사라진 것이다.
	if workerTaskTimeoutDefault == settleWrapUpPrompt {
		t.Error("worker 의 per-run 과 task-timeout 문구가 동일하다")
	}
	if plannerTaskTimeoutDefault == plannerWrapUpDefault {
		t.Error("planner 의 per-run 과 task-timeout 문구가 동일하다")
	}
}
