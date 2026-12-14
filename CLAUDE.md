# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

@AGENTS.md

AGENTS.md holds the project goal, the verified ONNX contract, dataset rules and
how to work with the owner (owner writes application code; give exact patches;
never stage, commit, merge, or discard without approval).

## Proposal scope

One project, submitted to two courses: CMP307 (database + ML integration) and
a web project course. The proposal promises:

- Browse transactions in a paginated table, filtered by type and by fraud or
  flagged status.
- Batch prediction runs with a trained model; each run stored with its results.
- Run review: precision/recall/F1 plus per-transaction predictions with
  confidence.
- Run detail page comparing predictions with ground truth (right vs. wrong).
- Minimal horizontal nav across: main page (start run + live status), old runs,
  model metrics.
- PostgreSQL loaded from `data/raw/PS_log.csv` through an unlogged staging
  table; Go REST API; React + Vite + shadcn/ui; scikit-learn → ONNX run in Go
  via `onnxruntime-go`.

The schema has since evolved beyond the proposal's five tables
(`model_artifact` split from `model_run`, plus `dataset`); the rationale is in
`docs/decisions.md`. Keep the documentation able to explain each deviation.

## Commands

Stack (needs `.env` from `.env.example`,
`backend/runtime/linux-x64/libonnxruntime.so`, and trained models in
`ml/models/`; full steps in `docs/setup.md`):

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres   # DB only (first start loads 6.3M rows)
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build       # DB + Go API on :8080
docker compose down -v                                                          # wipe DB; init.sql re-runs next start
```

Backend (`backend/`):

```bash
go test ./...                                   # all tests
go test ./internal/database -run TestName -v    # single test
ONNXRUNTIME_LIB=... ONNX_MODEL_PATH=... go test ./internal/onnx   # ONNX integration test (skipped otherwise)
```

Frontend (`frontend/`; Vite proxies `/api` to `localhost:8080`; no test runner):

```bash
npm run dev
npm run typecheck && npm run lint   # run after every frontend change
npm run build
```

ML (`ml/`; needs Postgres on the host port and `DB_HOST=localhost` in `.env`):

```bash
uv sync && uv run --env-file=../.env train-models   # writes ml/models/<artifact>/{*.onnx,metrics.json}
```

## Architecture map

- `db/init.sql` is the fresh schema plus seed; `db/migrations/` is only for
  existing databases.
- `backend/cmd/api`: `main.go` handles wiring and ordered shutdown (HTTP, then
  jobs, model sessions, ONNX Runtime, DB). `server.go` holds routes and the
  model/dataset handlers; `runs.go` holds run handlers and SSE status events
  (`GET /api/v1/runs/{id}/events`).
- `backend/internal/registry` finds artifact folders under `/models` on startup,
  registers them in `model_artifact` and loads their sessions eagerly.
- `backend/internal/onnx`: `runtime.go` sets up the runtime once per process;
  `model.go` manages one session per model.
- `backend/internal/prediction/runner.go` runs a batch job in a loop: read a
  chunk of dataset-scoped transactions with keyset pagination
  (`NextTransactions`), run inference, save predictions, then update the
  `model_run` status and metrics.
- `backend/internal/database` contains the SQL for each table plus CSV
  validation and import (`datasets_csv.go`: validate fully first, then import
  in one transaction).
- `frontend/src/features/<name>/{api,types.ts,index.ts}` holds the typed API
  clients per resource, built on `src/lib/api-client.ts` (`requestJson`).
  Pages are in `src/pages`, shadcn/base-ui primitives in `src/components`,
  and `@` maps to `src`.
- `docs/` holds the assignment documentation (architecture, database, setup,
  decisions, results, diagrams).

`.github/agents/paysim-reviewer.agent.md` (review checklist) and
`.github/skills/paysim-backend/SKILL.md` (backend workflow) are written for
another tool and are not loaded automatically. Read them before backend
reviews.

## Current status (2026-12-11, branch `feat/frontend-dashboard`)

Done: dataset schema, migration, list/upload API, CSV validation/import,
`dataset_id` scoping of runs; Run Predictions and Run History pages with live
status.

**Step plan (Figma-based, steps A1–G):**
`/home/cer/.claude/plans/cached-waddling-pudding-of-1ee81b77-54a6-4e24-b7c9-41a21a646934.md`.
Read it before continuing. Figma file key `2I73KewuRfSk6N8H6BQ1jw`; frame
node IDs are in the plan.

Done from the plan: A1 (`requestJson` surfaces the API's `{"error"}` message),
A2 (`uploadDataset` returns and is exported), A3 (`RunPredictionsPage` loads
the built-in dataset ID and sends `dataset_id`; `tsc -b` and lint pass),
B4 (`SourceState` discriminated union in `features/datasets/types.ts`,
exported from `features/datasets/index.ts`), B5 (controlled
`TransactionSource` in `features/datasets/components/`, exported from the
barrel; it uploads itself, reports every state via `onChange`, and aborts the
in-flight upload on replace, switch to sample, or unmount; files inside the
feature import siblings directly, never through `index.ts`), B6
(`RunPredictionsPage` holds `SourceState`, derives `datasetId` — `sample` →
built-in, `ready` → uploaded, else `null` — with per-state disabled reasons
and no fallback to sample). B6 surfaced a backend bug: the CSV digit check
rejected PaySim's E-notation balances, so the NUMERIC(19,4) check was removed
(owner-approved one-off code edit; see Confirmed decisions). C7
(`formatMetric` in `src/lib/format.ts`; `RunStatusBadge` in
`features/runs/components/`, exported from the barrel: completed = outline +
check icon, failed = destructive, queued/running = secondary; used in Run
History). Run History's "Open" column was removed (instructor feedback; the
Run ID link opens the run). C8 (`listRunPredictions` takes an optional
trailing `signal?: AbortSignal`, same pattern as `listRuns`). C9
(`RunDetailsPage` header card: `parseRunID` accepts only `/^[1-9]\d*$/`
safe integers; `getRun` + `getModels` via `Promise.all` with abort; back
link, title, status badge, model/threshold/count, four batch metrics
captioned "not training metrics"). C10 (`RunPredictionsTable` in
`features/predictions/components/`, exported from the barrel; own
`skip`/loading/error state, `PAGE_SIZE = 20`, "Try again" via a
`reloadCount` effect dependency; rendered below the header card with
`key={run.run_id}`; shows "of N" total).

Done after C10: shadcn refactor (`card`/`table` installed; Run Details header
is a `Card` with `role="region"`; Run History and `RunPredictionsTable` use
`Table` inside a `rounded-lg border overflow-hidden` wrapper, cells `p-4`,
heads `h-12 px-4 text-xs text-muted-foreground`; conditional classes via
`cn`). D12 (`ModelsPage`: training-vs-run callout, `Table` from
`getModels()` with no pagination since the catalog is small, loading/empty/
error states with "Try again" via `reloadCount`, footer count, `Card` linking
to `/`. `formatDate` added to `src/lib/format.ts` (`en-GB` "18 May 2026",
`—` on invalid). The first column shows `Artifact #id` + `model_type`
because the API has no artifact name (Figma shows `rf_paysim_v3`); it is not
a link, since there is no artifact page).

Done after D12: transaction browsing
(`GET /api/v1/datasets/{id}/transactions?type_name=&is_fraud=&skip=&limit=`,
`database.ListTransactions`, `features/transactions`, `TransactionsPage`
following Figma frames 72:148 desktop, 72:152 mobile, 72:156 states) and the
latest-run link to `/runs/:id` (E13).

Done: rate limit (F). `backend/cmd/api/rate_limit.go` keeps a
`golang.org/x/time/rate` token bucket per `RemoteAddr` IP (3 req/s, burst 3,
429 with `Retry-After: 1`), inside `requestLogger`. `requestJson` retries a 429
up to 3 times; `EventSource` does not go through it. Behind the Vite proxy and
rootless Docker every client shares one bucket (`172.19.0.1`).

Done: flagged filter on Run Details (2026-12-13).
`GET /api/v1/runs/{id}/predictions?is_flagged=` (count and page queries share
`runPredictionsWhere`); `RunPredictionsTable` has an All / Flagged /
Not flagged `ToggleGroup` that resets to page 1 (Figma node 81:179).

Done: README, setup docs with API reference, and architecture status (G).

Done: production setup (2026-12-13, decision #29). `frontend/Dockerfile` and
`nginx.conf` serve the build and proxy `/api`; `docker-compose.prod.yml` adds
`frontend` on `HTTP_PORT` (8080); `clientIP` in `rate_limit.go` prefers
`X-Real-IP`.

Done: C11 live Run Details (2026-12-13). `RunDetailsPage` opens SSE only while
`runToWatch` (loaded, matches the URL, not finished) is set; the predictions
table's `key` includes `isFinished`, so it reloads once on finish. The backend
publishes only at start and end, so the count does not climb mid-run.

Done: CMP307 stress test (2026-12-13, decision #30). Clean database baseline
and the `(dataset_id, transaction_id)` index fix are in `docs/results.md`
(499,999-row run 182.8s to 12.7s). Deep `OFFSET` pages (3.2s) and counts
(393ms) stay as documented limitations.

**Next, in order:**
1. Done (2026-12-14): the owner rewrote `datasets_csv.go`. Batches of 25,000
   reuse one slice; `isFlaggedFraud` must be in the header but its value is not
   checked. The 20-bad-rows report was dropped (owner: not needed): upload
   stops at the first bad row. Left to do: `docs/setup.md` and
   `docs/database.md` still say `isFlaggedFraud` is validated as 0/1.
2. CMP307 report, diagram files, GitHub remote, demo video, Medium post.
   Requirements: `~/Downloads/project_file_en.pdf`. Ready for next Tuesday's
   demo (owner said the report deadline was extended by a week).
3. E14 (recent runs table) and the Transactions nav link order, after the above.

Open as of 2026-12-13: `ml/models` holds only the 11-25 pair; the
`2026-12-12_*` model folders lost in an accidental delete are no longer in
`~/.local/share/Trash/files`. The repository has no git remote.

Note: `npm run typecheck` is now `tsc -b --noEmit`, so it checks the
project references (the old `tsc --noEmit` checked nothing).

## Commits

- The owner runs every `git add`/`git commit`. Claude proposes the file list
  and message only, and never stages or commits.
- Commit once per finished plan step, after `npm run typecheck && npm run lint`
  (frontend) or `go test ./...` (backend) passes.
- Use Conventional Commits, as in the history so far: `type(scope): summary`,
  imperative and lower case, no period. Types: `feat`, `fix`, `refactor`,
  `docs`, `chore`. Scopes: `frontend`, `api`, `backend`, `datasets`, `runs`,
  `docker`.
- Put docs and status-line updates in a separate `docs:` commit instead of
  mixing them into code commits.

Work style: one small plan step per chat. Show the code in chat for the owner
to type, then update the "Done"/"Next" lines above. Never edit application
code and never propose to: give the code in chat and explain why. Only
CLAUDE.md status lines and docs the owner asks for may be edited directly.

Remaining, in priority order: see **Next, in order** above, then:

4. **End of project (owner request, 2026-12-11):** once features are done,
   give the owner a full course explaining the whole app: backend (Go API,
   DB layer, ONNX runtime, prediction runner, SSE) and frontend (features,
   pages, state, API client), end to end. Skip the ML/training side; the owner
   knows it well. Then review the codebase and propose a refactor if one is
   warranted (proposal only; the owner decides and types it).

## Confirmed decisions

- "Flagged" means the model's `prediction.is_flagged` for a chosen run;
  PaySim's `isFlaggedFraud` is ignored (2026-12-12, decision #28).
- Stress testing (2026-12-12): after features and the rate limit, take a
  baseline, tune indexes from `EXPLAIN ANALYZE`, then refactor and re-measure
  with the same setup.
- CSV import does not check `NUMERIC(19,4)` precision: PostgreSQL rounds
  beyond 4 decimals (owner's call, 2026-12-11; the old digit check rejected
  PaySim's E-notation balances). A 32-bit `step` is still enforced.
- Eager model loading fits the small demo catalog.
- No backend CORS: production is planned as same-origin; development uses the
  Vite proxy.
- Stress-test numbers are not a formal benchmark. Always report the dataset,
  hardware, batch size, elapsed time, throughput, and resource use.
- The owner confirmed applying `db/migrations/001_add_datasets.sql` to their
  existing database.
- No separate "Open" link column in run tables: the instructor disliked it in
  the demo (2026-12-11). The Run ID cell is the link to `/runs/:id`. This also
  applies to the planned "Recent runs" table (plan step 14).
- Prefer shadcn/ui components over hand-rolled markup (owner, 2026-12-11).
  When a step needs one that is not in `src/components/ui/`, name it and ask
  the owner to install it (`npx shadcn@latest add <name>`); never install it
  yourself. Existing hand-rolled cards/tables get refactored later.
