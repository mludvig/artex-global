# Long side-question conversations and the context budget

English · [中文](CONTEXT_BUDGET.zh.md)

Fixed on 2026-09-11. The previous implementation treated the character count of the request JSON as the token count and inherited the main task's 32K output reservation, so with lots of HTML, JS, or tool results it rejected valid side questions up front.

> This document is translated from the original Chinese document (`CONTEXT_BUDGET.zh.md`). The original is kept unchanged so that changes in the upstream repository are easy to compare.

## Comparison with open-source implementations

- [Grok CLI side-question context](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/agent.ts#L739): extracts excerpts from the most recent user and assistant text, with a budget of about 2000 characters and at most 400 characters per item. This path does not keep a running side-question Q&A history.
- [Grok CLI independent request](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts): uses its own cancellation signal. The output limit is 2048 tokens when the model supports it. No tools are provided.
- [Grok CLI main-session compaction](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/compaction.ts): estimates tokens, keeps recent content, folds new content into the previous summary, and handles truncation across turn boundaries.
- [OpenCode session compaction](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/compaction.ts): estimates the whole request, reserves output and buffer, adds a rolling summary to recent content, and sends a summary request without tools. By default this implementation uses a recent-content budget of 8000 and a summary output limit of 4096 tokens.
- [OpenCode overflow recovery](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/runner/llm.ts): attempts overflow recovery only when assistant output has not started yet, and the call after recovery does not re-enter the same overflow recovery path.

ARTEX borrows the ideas of a separate output budget, recent content plus a rolling summary, and bounded recovery. It keeps norma v0.3.6's structured messages and tool pairing, does not copy Grok's text-excerpt approach, and does not write OpenCode-style main-session compaction events to the ARTEX main transcript.

## Request budget and execution

- Messages are estimated the same way norma does it: UTF-8 bytes per content block plus a 4/3 margin. The system prompt, tool schemas, and message wrapping overhead are counted on top. This estimate is not the model's exact token count.
- Side-question output defaults to at most 8192 tokens and never exceeds an output limit already set in the main configuration. The service environment variable `ARTEX_BTW_MAX_OUTPUT_TOKENS` sets a limit in the 256–32768 range; it does not change the product's default model or the main task's parameters.
- The input budget is the context window minus the output limit and a safety margin; when the window size is unknown, the platform default of 200K is used. The safety margin is 5% of the window, at least 128 tokens and at most 8192 tokens.
- Successful Q&A is loaded by increasing ordinal, at most 20 pairs at a time. Up to 20 pairs are kept verbatim, within a token budget of at most 1/4 of the input budget and no more than 16K.
- Q&A that exceeds the budget is folded into the rolling summary. The summary records its sources and the context point in time. Earlier assistant answers are not the same as fresh tool evidence, so on conflict the latest main snapshot wins.
- If the main context is still too long, only the older messages in the copy are summarized, and up to 8K tokens of recent content are kept. The cut point never splits a tool call from its result. If a single group is too large, the whole group goes into the summary.
- Summary input is split safely on UTF-8 boundaries to fit the window space actually left, and the output limit is 2048 tokens. Empty summaries, truncated responses, tool calls, and summaries over budget are never written to the cache. A single side question makes at most 12 summary calls, all under the same 120-second timeout. When the limit is hit, it fails clearly instead of looping forever.
- If the model first reports a context overflow and has not yet emitted text or a tool call, the context is reduced further and the request is retried at most once. If the estimated size does not shrink, recovery stops immediately. Other model errors and partially streamed output do not trigger this recovery.
- All usage already counted, including summaries, failed attempts, and usage at cancellation time, accumulates on the same side-question request. If the Provider returns no usage, only 0 is recorded; estimates are never presented as actual usage.

## Persistence and UI

`side_question_sessions.memory` stores the summary of older Q&A, the ordinal it covers, and main-context summaries cached per snapshot identity. `side_question_requests.context_info` stores the preparation stage, the number of pairs actually re-sent, the summary usage breakdown, and the budget estimates.

A summary is saved only while the original request is still running and the clear version matches. Clearing also wipes the cache, and late writes do not bring cleared data back. A new snapshot does not reuse the previous snapshot's summary. The summary fields are saved with v3 task archives; restoring an older v3 that lacks the fields fills them with an empty object, and v1·v2 remain compatible.

POST accepts and returns the request first; preparation and compaction run in the background without holding the admission lock or a database transaction. The SSE stream and the history view show the preparation, Q&A consolidation, copy compaction, and answer stages. A compaction failure is saved as the failed terminal state of that side-question request. The frontend keeps the error, restores the draft of the question that just failed, and does not cover the input box with a floating notification. History polling no longer clears submission errors either.

## Verification record

- Replaying 19·20·21·50 pairs, keeping old conclusions beyond 20 pairs, reusing the summary cache after a restart: automated, passed.
- Very long Chinese answers with code context, request budget splitting, tool pairing, snapshot immutability, cache invalidation on a new snapshot: automated, passed.
- Summary failure, cancellation, truncation, over-length, and tool returns; clear races; the call limit; a single overflow recovery and no retry of partial streams: automated, passed.
- On a separate PostgreSQL: paging, restart, v1·v2·v3 archives, archive restore of the summary cache and budget metadata, older v3 without the new fields, and 20 parent sessions sharing four concurrency slots: passed.
- Building the Go candidate service, the frontend TypeScript check, Biome on the modified components, and a Next.js production build in a separate directory: passed.
- Using the built-in browser with a standalone UI fixture at 1280×720 and 390×844, verified the Q&A consolidation stage, the summary scope notice, draft restore after failure, no floating error notification, no horizontal overflow, and no console errors. The temporary fixture was removed.
- A read-only replay of Worker snapshots already present locally passed the new budget check. For example, Worker #3's 293085-character snapshot is no longer wrongly rejected by local character counting. This item made no external model calls.
- A live conversation test that would have sent a private Worker snapshot to Grok was rejected by automatic approval review and did not run, so it does not count as passed.
- On 2026-09-11 00:37 the local backend was restarted at the user's request, keeping the original database, data directory, and login settings. The SHA-256 of the running executable matched the candidate binary, and `/api/health` returned healthy on both the backend and the frontend proxy.

Verification commands (separate test DB only):

```sh
go test -race ./sidequestion ./db ./server -run 'TestSide|TestCheckpoint|TestSnapshot|TestBuildRequest|TestService|TestMainSide|TestTaskArchive' -count=1
go build ./cmd/artex
npx tsc --noEmit
npm run build -- --webpack
```

The frontend production build used a separate copy so it would not overwrite the current preview's `.next`. The candidate service is in `/private/tmp/artex-btw-budget-candidate` and was copied to `/private/tmp/artex-btw-preview/artex` to run. The original binary was backed up as `artex.before-context-budget` in the same directory.
