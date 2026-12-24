# Uptime Monitor

Checks websites and APIs on a schedule, records the results and alerts on Discord when one goes down.

**Status:** skeleton. The services start and connect, and the API has a single-user login and manages monitors; scheduling, checks, alerts and the web app come next.

- `api`: HTTP API (Go, Echo)
- `scheduler`: queues a job on Redis Streams for each monitor that is due
- `worker`: runs the checks and opens or resolves incidents; run as many as needed
- Postgres holds `monitors`, `checks` and `incidents`

## Run

```sh
docker compose --profile app up -d --build
curl http://localhost:1324/readyz
```

The dev login is `dev@example.com` / `dev-password`. To use your own, put the three login values from
[backend/.env.example](backend/.env.example) in a `.env` next to `docker-compose.yml`.

Postgres and Redis only, with the API running natively (first copy `backend/.env.example` to `backend/.env` and fill in the login values):

```sh
docker compose up -d
cd backend && go run ./cmd/api
```

## Check

```sh
cd backend && go vet ./... && go test ./...
```

The tests of the SQL are skipped unless `TEST_DATABASE_URL` points at a Postgres, such as the one from
`docker compose up -d` (`postgres://postgres:postgres@localhost:5433/uptime?sslmode=disable`).
They use a schema of their own and leave the data alone.

## Docs

Open in a browser: [architecture (Thai)](docs/architecture/index.html), [architecture (English)](docs/architecture/index.en.html).
