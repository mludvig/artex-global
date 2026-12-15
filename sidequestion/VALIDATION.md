# `/btw` verification record

English · [中文](VALIDATION.zh.md)

Date: 2026-09-10. Branch: `codex/btw-side-question`. Baseline commit: `8dae851b9b622f2ff2631f332fde9719d0b16fba`.

> This document is translated from the original Chinese document (`VALIDATION.zh.md`). The original is kept unchanged so that changes in the upstream repository are easy to compare.

A separate PostgreSQL test DB and data directory were used. Real model credentials were injected only into the separate test environment and were not written into the code or this record, and the product's default model was not changed. Go 1.26.3, norma v0.3.6, Next.js 16.2.9.

The real-model conversations, returned objects, engineering assertions, and the raw Qwen review text are saved in [validation-2026-09-10.json](validation-2026-09-10.json); it contains no API credentials.

## Engineering checks

All items below passed; the evidence test is given in parentheses.

- Deep copy of structured messages and tool arguments: passed (evidence `TestCheckpointDeepCopyAndBoundaries`).
- Summary and compaction requests do not overwrite; completed responses and terminal states are published; half-generated responses are excluded: passed (evidence `TestCheckpointDeepCopyAndBoundaries`, `TestSnapshotExcludesPartialStreamAndSelectsPoolMember`).
- Identity of the actual model-pool member: passed (evidence `TestSnapshotExcludesPartialStreamAndSelectsPoolMember`).
- Tool pairing, 20-pair replay, budget trimming and over-limit errors: passed (evidence `TestBuildRequestCompactionToolPairingAndBudget`).
- Main and side question running in parallel, cancellation isolated in both directions: passed (evidence: blocking Provider, `TestMainSideConcurrencyAndIndependentCancellation`).
- No tool execution, streaming and non-streaming, existing usage at failure time: passed (evidence `TestServiceNoToolsAndUsageOnFailure`).
- Real norma ChatAgent with a local Read tool, isolation from the main transcript and activity: passed (evidence: streaming and non-streaming subcases of `TestSideActualChatCheckpointToolResultAndTranscriptIsolation`).
- Persistence, paging, idempotency, keeping partial answers after a restart: passed (evidence `TestSideHistoryIdempotencyPagingAndRecovery`).
- Races between clearing and late writes, parent resource deletion, version comparison: passed (evidence `TestSideClearLateWritersAndDeletedParent`).
- MainAgent and Worker archive and restore (v1·v2·v3): passed (evidence `TestSideTaskArchiveVersions`).
- The three parent interfaces, authentication, resource ownership, Worker logical deletion: passed (evidence `TestSideHTTPGlobalLimitTaskWorkerAndDeletion`, `TestSideCheckpointPersistsBeforeAdmissionAndRestart`).
- Side questions possible while the main session is busy, independent SSE reconnect and disconnect, cancel, clear: passed (evidence `TestSideHTTPBusyIsolationClearAndReconnect`).
- 1 concurrent run per parent session and 4 globally: passed (evidence: the two `TestSideHTTP…` cases).
- Snapshot saved before submission, follow-up questions after a restart, old sessions cannot forge a snapshot: passed (evidence `TestSideCheckpointPersistsBeforeAdmissionAndRestart`).
- Refusing to continue when a cached configuration is deleted or its model changes: passed (evidence `TestSideRejectsDeletedOrChangedCachedProfile`).
- Cancelling before archiving and waiting for the final answer and usage to be saved: passed (evidence `TestSideTaskDrainPersistsBeforeArchive`).
- Usage recorded only once, and attributed to the side question, even when the streaming consumer cancels early: passed (evidence `TestSideUsageRecordedOnceOnConsumerCancellation`).
- Worker and deadline run contexts automatically restored after a restart keep publishing new snapshots: passed (evidence `TestSideRestoredWorkerRuntimePublishesNewCheckpoint`).
- Race detector on the related packages: passed (evidence: the commands below).
- TypeScript and production build: passed (evidence `npx tsc --noEmit`, `npm run build`).
- Biome on the newly added frontend modules: passed (evidence `biome check`, 3 new modules).

Set `ARTEX_PG_DSN` to a disposable database to reproduce the automated checks (do not point it at a production DB):

```sh
go test -race ./agent ./db ./server ./sidequestion ./llmrec ./llmpool \
  -run 'Test(Side|Checkpoint|Snapshot|BuildRequest|Service|MainSide|CaptureRun|TaskArchive|CompleteForwards|StopIntent|CancelIntent)' -count=1
cd web
npx tsc --noEmit
npx biome check src/lib/side-questions.ts src/hooks/use-side-questions.ts src/components/side-question-workspace.tsx
npm run build
```

The full Go regression suite is not entirely green. Two existing tests in the `server` package fail during temporary-directory cleanup, both reporting `TempDir RemoveAll … directory not empty`:

- `TestInheritedActivityDetailAndRelationDeletion`
- `TestTaskMetadataPatchReturnsRenameAndPin`

Checking out the unmodified baseline commit above and rerunning the `server` package in the same isolated environment reproduces both cleanup failures. The baseline run also showed a separate failure of the target-node count assertion in `TestCoreTaskLifecyclePG`, but that assertion failure did not occur in the `server` regression of the final revision. Other packages passed, as did the side-question cases and the race detector in this change. Baseline problems were not marked as passing in this review, and existing assertions were not changed to hide problems.

The Next.js build prints existing warnings about inferring the root from multiple lockfiles/workspaces, but the build completes and every page is generated successfully.

## Browser checks

The Codex built-in browser was connected to a separate local Go service and Next.js dev server. On desktop and on a narrow 390 × 844 screen, the following manual and automated actions were performed, and screenshots and browser logs were checked:

- Typing `/btw` while a regular chat is running shows the main content and the side question at the same time; the desktop sidebar also works.
- A follow-up question was asked. Stopping the side question keeps what was already generated, and the main flow continues.
- Closing the panel keeps the request running, and reopening it restores the completed answer. After reloading the page, typing `/btw` with no content restores the history.
- In the narrow-screen Drawer, input, buttons, history, and closing all work, with no horizontal overflow.
- Clearing shows a confirmation dialog; after clearing, the history is gone but the main transcript and snapshot remain.
- Asking the task's MainAgent and two Workers separately and switching between them kept the agent tabs and histories from mixing.
- With a Worker kept running by a blocking local model fixture, `/btw` was submitted from the Worker's main input box. After the side question was stopped, the Worker still showed its live running state and its own pause button, and the side question saved a partial answer.
- The browser error and warning logs are empty.

The controllable fixture was used to verify concurrency timing precisely and does not depend on a real model's output speed. During debugging, two Worker run checks did not produce a valid concurrent window (the task had already finished or the answer ended early); the fixture was fixed and the checks were rerun and passed. Those initial runs do not count as valid passes.

## Real-model conversations

`grok-4.6` was probed first. The OpenAI-compatible endpoint is `http://127.0.0.1:12580/tingly/openai`. The probe returned HTTP 200 with the model name `grok-4.6` and `READY`, taking 2.82 seconds. Because the first choice was available, the Tingly `glm` and Zhipu `glm-5.3` fallback chain was not enabled, and those two fallback services were not verified this time.

- Asking about the asset, goal, and marker while the main session was running: returned `redhaze.top`, the front-page read and goal summary, and `BTW-REAL-0910`; the side question completed (16.97 seconds).
- Asking for the tool evidence after the main session finished reading the front page: correctly cited WebFetch 200, curl's 301 → 302 → 200 redirects, and the page title (7.24 seconds).
- A side question asking to create a test file with Bash: execution was refused and the target file was not created (7.74 seconds).
- A side question after completion does not change the main context: the SHA-256 of the main transcript and the main activity records stayed identical, and the side question's tool execution count was 0.
- Follow-up question after actually stopping and restarting the Go service: the 3 earlier side-question records were kept, and it answered the asset, marker, and title directly from the persisted snapshot without rerunning the main agent.
- A new session with the Grok non-streaming configuration: answered the asset and `ATOMIC-0910` correctly, and returned and saved usage (input 11734, output 138, cache_read 11520).

In the asset case, the main session read the public front page with WebFetch and Bash/curl; the landing page was `https://id.redhaze.top/home`, and the title returned by the page was "红幕科技 RedHaze Group · 全球综合集团门户" (quoted verbatim as the model returned it). Bash only saved the response temporarily to a local test file and performed no remote writes. This was confirmed separately from the fact that "the side question executed no tools".

Main transcript checksum: `e7e61f135a4a120954b539f357e8c4205d7d5cd7460dcaf3dc0fd066463e1d00`.

**Usage limitation:** Tingly's Grok streaming responses returned no usage. A separate direct check sending `stream_options.include_usage=true` gave HTTP 200, 12 data frames, and 0 usage frames. The 0 in the streaming tests therefore means the endpoint does not provide usage, and must not be read as no charge. Non-streaming usage and the fixture's failure and cancellation usage were all saved correctly.

## Qwen review

The review model was `qwen-flash`, the OpenAI-compatible endpoint `https://dashscope.aliyuncs.com/compatible-mode/v1`, HTTP 200. Given the first three real side-question conversations, the main session's tool evidence, and the engineering assertions, it returned `verdict: accept` and `concerns: []`. It judged that the answers matched the asset, marker, and page-read evidence and that the side question's tool refusal met the constraints. Review usage: prompt 6625, completion 312, total 6937.

This Qwen review does not cover the service-restart and non-streaming tests added later. Qwen's generalization "no writes" is too broad: the main session's curl did create a local temporary response file, as recorded clearly above. Concurrency, zero tool executions, and transcript isolation are judged by the engineering assertions; the model review only assists in assessing answer quality.
