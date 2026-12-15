# 0002 — The JWT signing key lives in its own persisted directory

Status: accepted (2026-12-15)

## Context

The HS256 key that signs console sessions (mixed with the stored password hash,
see `Server.signingKey`) was read from, or generated into, the binary's base
directory: `/app/jwt.key` in the container. Only `/app/data` and `/app/skills`
are bind-mounted, so every `docker compose up --force-recreate` started without
a key, generated a new one, and invalidated every issued cookie. The console
logged the operator out on each restart.

The obvious home, `data/`, is the wrong one: it is the agent workspace root, and
agents have file tools rooted there, so the signing key would become readable
by the model and by any file-browsing path.

## Decision

- `config.KeyDir()` resolves `ARTEX_KEY_DIR`, else `BaseDir()` (a standalone
  binary keeps its key next to itself, as before).
- `docker-compose.yml` sets `ARTEX_KEY_DIR=/app/secrets` and bind-mounts
  `./secrets` there (directory 700, key 600). The directory is git-ignored.
- `loadOrCreateJWTKey` creates the key directory when missing and keeps the
  existing migration out of `dataDir`.

## Consequences

- Restarts, recreates and `docker compose down` keep sessions valid.
- Deleting `./secrets/jwt.key` logs everyone out and does nothing else; there is
  no data loss, only re-authentication.
- A key already generated inside an old container is not migrated
  automatically. Copy it into `./secrets` before the first recreate if existing
  sessions must survive.
- In-place binary self-update is unaffected; the key is no longer next to the
  executable.

## Alternatives considered

- **Keep the key in `./data`.** One mount, no new config, but it exposes the
  signing key to the agent's file tools and to anything that browses the data
  root. Rejected.
- **Bind-mount a single file `./jwt.key:/app/jwt.key`.** No code change, but
  Docker creates a *directory* when the host file is missing, which turns a
  fresh clone into a confusing startup failure. Rejected.
- **Named volume `artex-secrets:/app/secrets`.** Equivalent across recreates,
  but opaque on the host; `data/` and `skills/` are bind mounts, so a bind mount
  keeps the key inspectable and backup-friendly.
