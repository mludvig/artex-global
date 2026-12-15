# ARTEX `/btw` side questions

English · [中文](README.zh.md)

Regular chat, a task's MainAgent, and the Workers the current task launched itself each support side questions that are kept separate from the main conversation. Type `/btw question` in the main input box to submit a side question; type `/btw` with no content or press the "Side question" button to open the earlier side-question history. On desktop it appears as a resizable sidebar; on mobile, as a Drawer.

A side-question answer is generated from a snapshot of the agent's context taken when the question was submitted, and supports streaming display, follow-up questions, stopping, and clearing. Closing the panel, reloading the page, or losing the SSE connection does not cancel the model request. Stopping affects only the side question currently in progress; clearing cancels side questions and also deletes the side-question history, but leaves the main context snapshot intact.

> This document is translated from the original Chinese document (`README.zh.md`). The original is kept unchanged so that changes in the upstream repository are easy to compare.

## Scope of the implementation

It uses Go, norma v0.3.7, Next.js, and the existing Markdown · ResizablePanel · Drawer · AlertDialog components as they are; it does not modify the norma source or add new dependencies for side questions. The Planner, Workers inherited from another task, and promotion of tool-style subtasks are out of scope for this change.

```mermaid
flowchart LR
    A[Main agent QueryDeps] --> B[Actual Provider binding]
    B --> C[Immutable structured snapshot]
    B --> D[Main agent's normal tool loop]
    C --> E[(Latest snapshot in PostgreSQL)]
    E --> F[Snapshot + recent successful side-question Q&A + question]
    F --> G[SideQuestionService single Provider request]
    G --> H[(Separate side-question history and usage)]
    H --> I[Cumulative answer SSE / side-question panel]
```

- `capture.go` marks requests as main-loop requests only from `Options.Deps.CallModel` · `CallModelSync`. The Provider decorator sits inside each individual model, that is, after the routing pool has picked a model from outside, so it records the model that was actually selected. Compaction requests and summary requests do not overwrite the snapshot.
- A snapshot is published when a request starts, when the model completes a response, and when the run reaches a terminal state. Half-finished responses still being generated are not published. Tool calls stay paired through norma's `MessagesForAPI`, and tool results enter the snapshot at the next main model request or at the run's terminal state. If streaming is interrupted, the last valid boundary is kept.
- The snapshot uses a JSON deep copy to preserve the structured messages, system prompt, tool definitions, and generation parameters. Model inference never holds the snapshot lock or a database transaction.
- `SideQuestionService` calls an individual Provider. If needed, it first builds a side-question summary; the final answer is retried once, with a smaller context, only when the context first exceeds the limit and no text or tool call has been emitted yet. It does not create a new agent session, does not connect to the tool executor, the main transcript, the activity stream, or the task graph, and does not go through the task's model failover chain. The answer keeps the tool definitions for compatibility with the existing structured tool context; summary requests are given no tools. Newly returned tool calls have no execution path.
- Each parent session has at most one running request, each service process at most four, and a single request times out after 120 seconds. Side questions use their own cancellation context under the service lifecycle.
- A side-question request stores a reference to the model configuration and a summary of non-sensitive identifying information, and fetches credentials from the existing configuration at request time. If the configuration is deleted, or identifying fields such as the model, protocol, or address change, it asks you to run the main agent first to refresh the snapshot. Tests do not change the product's default model.

## Persistence and recovery

`db/schema.sql` creates the `side_question_sessions` and `side_question_requests` tables automatically. The first stores the parent resource, the latest snapshot, the run number, the version, and the clear version; the second stores the question, the cumulative answer, the status, the model, the snapshot time, usage, the event sequence number, and the page ordinal.

The parent session key is the conversation ID, or the task ID, exploration ID, and intent ID combined. Workers do not use reusable execution slot names.

Snapshots are merged per parent session and flushed once every 250 milliseconds; the database compares `(run_id, version)` so an older version cannot overwrite a newer one. The selected snapshot is saved once more right before a side question is submitted. If the save succeeds, the large in-memory snapshot is released; if it fails, the not-yet-written version is kept. The cumulative answer is written at most once every 250 milliseconds as streaming events arrive, and saved immediately at the terminal state, with a bounded number of retries on database errors.

When the service starts, requests left in the `running` state are marked `interrupted`; partial answers and usage already saved in the database are kept, and the requests are not re-run automatically. The most recently saved context can be used for the next question right away. If an old session has no snapshot, you are asked to run the main agent first; the context is not rebuilt from the UI activity records.

Clearing bumps the clear version and deletes the requests, and a conditional update keeps late callbacks from writing them back. Physically deleting a parent resource relies on foreign-key cascades; logically deleting a Worker deletes its side-question data in the same transaction and then rejects snapshots that arrive afterwards. Archiving a task first blocks new requests, waits for the main flow to stop, cancels side questions, and waits for them to be persisted. The archive format is v3 and stays compatible with v1 · v2, which have no side-question tables.

The history is stored in full and returned at most 20 items per page, keyed by an ordinal cursor. Model requests re-send up to 20 pairs of the most recent successful Q&A verbatim, limited to a token budget, and older Q&A is kept in a separate rolling summary. When the main context exceeds the budget, only the older part of the side question's copy is summarized, and recent structured tool calls and their results are kept. Summaries, preparation progress, and usage all fall under the same side-question concurrency, cancellation, and 120-second timeout rules. For details, see [Context budget and open-source references (CONTEXT_BUDGET.md)](CONTEXT_BUDGET.md).

## HTTP contract

The following paths are used as `{parent}` and follow the existing authentication and resource checks.

- `/api/conversations/{id}`
- `/api/tasks/{id}/chat`
- `/api/tasks/{id}/intents/{iid}`

Responses and behavior per request:

- `GET {parent}/side-questions?before={ordinal}` returns `items` sorted newest first, together with the in-progress run state (`current`), snapshot metadata (`snapshot`), and the next cursor (`next_cursor`). A cursor of 0 means the newest page, or that there is no next page.
- `POST {parent}/side-questions` takes JSON of the form `{ "question": "…", "client_request_id": "UUID" }`. A new request returns 202 with the request object; if the ID and question match an existing one, it returns the existing object with 200.
- `DELETE {parent}/side-questions` cancels and clears the side-question Q&A of the current parent session.
- `GET /api/side-questions/{requestID}/events` sends `snapshot` SSE events, where `id` is an increasing sequence number and `data` is the full cumulative request object. When a clear happens, it sends `cleared`.
- `POST /api/side-questions/{requestID}/cancel` cancels a request explicitly; the terminal state can be read from the history or the SSE stream.

Questions are at most 4000 characters. It returns 409 when there is no snapshot, the model configuration changed, the same parent session is busy, or an idempotency ID conflicts, and 429 when the global concurrency limit is hit. Each SSE connection first sends the cumulative state, so the client does not depend on text chunks it received earlier. The frontend merges answers by request ID and sequence number and discards stale callbacks when the parent session changes or is cleared.

## Verification and references

Automated checks, real-model use, and known limitations are recorded in [VALIDATION.md](VALIDATION.md).

The independent-request approach follows [Grok CLI's side-question.ts (pinned commit)](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts), and execution isolation follows [OpenCode (pinned commit)](https://github.com/anomalyco/opencode/tree/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b). ARTEX uses norma's structured messages for the context and does not stitch text together from frontend logs.
