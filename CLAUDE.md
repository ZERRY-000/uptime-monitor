# Uptime Monitor
Learning project: queue + workers, then observability (v2) and Kubernetes (v3). Go (Echo v5, pgx v5, go-redis v9), Postgres 17, Redis 8. React 19 + TypeScript frontend (Vite, Tailwind v4, TanStack Query, Recharts).

## Layout
- `backend/cmd/{api,scheduler,worker}`: one Go module, three binaries, one Docker image.
- `backend/internal/store`: Postgres + Redis connections. `internal/queue`: stream and group names. `internal/auth`: single-user login; put private routes in the `private` group in `internal/router`.
- `backend/migrations`: golang-migrate, `NNNNNN_name.up.sql` / `.down.sql`.
- `frontend/src`: `api/` is the only place that calls the API, `pages/`, `features/`, `components/ui/`, pure logic with tests in `lib/`. The browser calls `/api/...`; Vite and `frontend/nginx.conf` strip the prefix (one origin, no CORS).
- `docs/architecture/`: overview (`index.html` Thai + `index.en.html`). Planned parts are marked as planned: update both when they get built. After editing `diagrams/*.drawio` or `docs/er-diagram.drawio`, run `bash docs/architecture/export-diagrams.sh`.
- `docs/backend/<package>/`: HTML docs per Go file, built from `docs/_src/` by the `html-docs` skill.

## Rules
- IDs: UUID v7 generated in Go, never by the DB.
- Soft delete on `monitors`: every query filters `is_delete = FALSE`.
- Redis can deliver a job twice: every worker write must be safe to repeat (`UNIQUE (monitor_id, scheduled_at)`).
- Monitor URLs are untrusted: the worker must refuse private, loopback and link-local IPs at dial time, also after redirects.
- 3 failures in a row open an incident; alert once on down and once on recovery.
- After a schema change, update `docs/er-diagram.drawio`.
- Every up migration has an exact down. Never edit one that is on main; add a new one.
- Commits: conventional style.

## v1 scope
Single user from env, monitor CRUD + pause, scheduled checks, incidents + Discord alerts, dashboard (status, uptime %, latency), delete checks older than 30 days.
Later: v2 SSE, public status page, Prometheus + Grafana. v3 Kubernetes (kind).

## Commands
- DB + Redis: `docker compose up -d` (ports 5433, 6380)
- Whole stack: `docker compose --profile app up -d --build` (web on 8081, API on 1324)
- Web dev server: `cd frontend && npm run dev` (5174, proxies to 1324)
- Check: `cd backend && go vet ./... && go test ./...`; `cd frontend && npm run lint && npm test && npm run build`

## Keeping the owner up to date
The owner follows the project through summaries, not by reading all the code.
- One small PR per piece of work. The PR description says, in plain words: what it does, why this way, how to try it.
- With every PR, write `_private-docs/pr/NNN-short-name.md` from `_template.md` there, and update `_private-docs/progress.md`: the status lists and the PR table, newest first. In Thai. The folder is git-ignored, so it exists only in the main checkout, never in a worktree.
- At the start of a session, mark PRs merged since then as merged in both files.
- "How to try it" must be steps you ran yourself, with the result to expect.
- Point out the few lines worth reading when the PR brings in something new (queue, locking, concurrency).
