# Repository Guidelines

## Project Structure

ARTEX combines a Go backend with a Next.js frontend. The binary entry point is `cmd/artex/`. Backend packages live at the root, including `server/` for HTTP handlers, `agent/` for orchestration, and `db/` for PostgreSQL persistence. Go tests sit beside the code they exercise. Frontend routes and components live in `web/src/`, with static assets in `web/public/` and translations in `web/messages/`. Use `docs/` for design notes, `screenshots/` for documentation images, and `detections/` for defensive rules and their test fixtures. Do not write ADRs in this repository; this overrides any global ADR instructions.

## Build and Development

Use Go 1.26.3 or newer and Node.js 22. From the root, run `go build ./...` to compile all Go packages and `go vet ./...` for static analysis. For frontend work, run `npm ci` inside `web/` to install locked dependencies. Run `npm run dev` there for the Next.js dev server or `./dev.sh` from the root to start the backend and frontend together against your local configuration. Run `npm run build:static` in `web/` to reproduce the CI static export and TypeScript check.

## Style and Localization

Format Go with `gofmt`, which uses tabs for indentation. Web code uses Biome with two-space indentation and double quotes. Run `npm run check` in `web/` to verify lint and formatting. Add UI strings through message keys, preserve internal agent prompts, and run `npm run check:i18n` to validate locale keys.

## Testing

Use Go's `testing` package with `TestXxx` functions in `*_test.go` files. Run `go test ./... -count=1` for the database-free suite. For PostgreSQL integration tests, set `ARTEX_PG_DSN` to a disposable PostgreSQL 16 database and run the affected package individually against an empty database. Keep Vitest tests alongside frontend code as `*.test.ts`, `*.test.tsx`, or `*.test.mjs` and run `npm run test -- --run` from `web/`. For Markdown edits, run `python3 -I scripts/check-doc-links.py` from the root.

## Commits and Pull Requests

Use Conventional Commit subjects such as `fix(web): handle report loading errors`, with an optional scope. Keep commit messages to a simple one-line subject with no long description body. Discuss larger changes in an issue first. Fill out the PR template with what changed, why, related issues, and verification results. Attach screenshots for UI changes and add an Unreleased entry to `CHANGELOG.en.md` for user-facing changes.
