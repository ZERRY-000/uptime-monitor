# Uptime Monitor

Checks websites and APIs on a schedule, records the results and alerts on Discord when one goes down.

**Status:** skeleton. The services start and connect; scheduling, checks, alerts and the web app come next.

- `api`: HTTP API (Go, Echo)
- `scheduler`: queues a job on Redis Streams for each monitor that is due
- `worker`: runs the checks and opens or resolves incidents; run as many as needed
- Postgres holds `monitors`, `checks` and `incidents`

## Run

```sh
docker compose --profile app up -d --build
curl http://localhost:1324/readyz
```

Postgres and Redis only, with the API running natively:

```sh
docker compose up -d
cd backend && go run ./cmd/api
```

## Check

```sh
cd backend && go vet ./... && go test ./...
```

## Docs

Open in a browser: [architecture (Thai)](docs/architecture/index.html), [architecture (English)](docs/architecture/index.en.html).
