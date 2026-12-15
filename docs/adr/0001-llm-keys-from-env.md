# 0001 — LLM API keys come from the environment, never silently from the DB

Status: accepted (2026-12-15)

## Context

LLM profiles stored their API key in `llm_profiles.api_key` in plaintext. Once a
profile was globally active, its stored key always won over `.env`. Rotating the
token in `.env` then had no effect: an expired key kept shadowing a valid one,
and tasks failed with `401 "Bearer Token has expired"`.

Keys are operator secrets. The instance already has `.env` as the deployment
surface (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`), and container recreation is the
normal way to pick up a rotated token.

## Decision

- `agent.ConfigFrom` resolves an empty key from the environment by format:
  `OPENAI_API_KEY` for `openai` / `openai-responses`, `ANTHROPIC_API_KEY` for
  `anthropic`. A stored profile key, when present, still wins.
- The profile dialog stores a key only when the user types one. An empty field on
  edit keeps the existing key; an explicit `clear_api_key` action removes it and
  returns the profile to the env fallback.
- Key resolution for test/model-list is: form input > stored profile key >
  active config > `.env`.
- The legacy `/api/llm` save path persists the raw request key, never the
  env-resolved one.

## Consequences

- Rotating a token is a `.env` change plus a container recreate; profiles that
  never stored a key pick it up automatically.
- A profile can be tested before its key is added to `.env`, because the dialog
  key is used for Test/Fetch even when it is not persisted.
- Profiles with a stored key still shadow `.env`. That is deliberate: an
  explicit per-profile override should not be silently replaced. Clearing it is
  one click in the dialog.

## Alternatives considered

- **Always ignore DB keys, env only.** Simplest and safest, but removes the
  ability to test a candidate key from the UI and breaks existing profiles that
  legitimately use different keys.
- **Store the name of an env var per profile.** More flexible for many keys, but
  adds a schema field and UI for a need we do not have yet.
- **Keep persisting the key unconditionally.** Rejected: stale secrets linger in
  the database and silently shadow `.env`, which is exactly the failure this ADR
  fixes.
