# CLAUDE.md

@AGENTS.md

## Commands

Needs `.env` (from `.env.example`), the ONNX Runtime library and trained models;
full steps in `docs/setup.md`.

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build   # DB + Go API on :8080
docker compose down -v                                                      # wipe DB; init.sql re-runs

cd backend  && go test ./...
cd frontend && npm run dev                                                  # proxies /api to :8080
cd frontend && npm run typecheck && npm run lint                            # after every frontend change
cd ml       && uv sync && uv run --env-file=../.env train-models            # DB_HOST=localhost
```

## Code map

- `db/init.sql`: fresh schema and seed.
- `backend/cmd/api`: `main.go` (wiring and shutdown), `config.go` (env vars).
- `backend/internal/api`: `server.go` (`NewHandler`, routes, health),
  `middleware.go`, `ratelimit.go`, `respond.go` (JSON, errors, parameters), one
  file per resource (`models`, `datasets`, `transactions`, `runs`,
  `predictions`), `events.go` (run updates, SSE).
- `backend/internal/`: `database` (SQL per table, dataset import), `paysim` (CSV parser, type codes),
  `prediction/runner.go` (chunked batch job), `onnx` (runtime, model sessions),
  `registry` (loads `/models` into `model_artifact`).
- `frontend/src`: `features/<name>` (API client, types, components), `pages`,
  `components`, `lib`. `@` maps to `src`.
- `docs/`: architecture, database, setup, decisions, results.
