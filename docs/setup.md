# Setup

## Stack

| Part | Technology | Version |
| --- | --- | --- |
| Database | PostgreSQL | 18.x.x (postgres:18-alpine) |
| Backend | Go | 1.27.x (`golang:1.27-trixie` builder, `debian:trixie-slim` runtime; module requires 1.27.1) |
| Frontend | React + Node + Vite | ^19.3.1 + v24.21.0 + ^8 |
| ML | Python + Scikit-learn + ONNX + uv | >=3.11.0 + >=1.9.1 + >=1.23.2 + 0.13.7 |
| Containerization | Docker | 29.9.3, build 5457199aa5 |
| Orchestration | Docker Compose | 5.7.0 |
| Web server | Nginx (production) | `nginxinc/nginx-unprivileged:stable-alpine` |

## Requirements

- Docker and Docker Compose
- Node.js (frontend), `uv` and Python 3.11 (ML, dev only)
- PaySim CSV from Kaggle, saved as `data/raw/PS_log.csv`
- The Linux x86-64 ONNX Runtime 1.31.0 shared library at
  `backend/runtime/linux-x64/libonnxruntime.so`

### 1. Configure

```bash
cp .env.example .env
```

Set `POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` for Compose. For
training from the host, also set `DB_HOST=localhost` and `DB_PORT=5432` so the
Python training script can connect through the port published by the
development Compose file. Do not commit `.env`.

The ONNX Runtime library and generated model files are currently Git-ignored
while they may still change. The plan is to include the selected runtime and
model artifacts in the repository once they are finalized; they are not being
committed yet. Until then, a fresh clone must be supplied with the Linux x86-64
CPU shared library compatible with ONNX Runtime 1.31.0 at the path listed
above. Generate model artifacts in `ml/models/` by following step 4.

To supply the library, download `onnxruntime-linux-x64-1.31.0.tgz` from the
[ONNX Runtime releases](https://github.com/microsoft/onnxruntime/releases) and
copy `lib/libonnxruntime.so.1.31.0` to
`backend/runtime/linux-x64/libonnxruntime.so`.

### 2. Start PostgreSQL (development)

Start PostgreSQL first; model training and batch prediction require a running
database:

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres
```

- The first start loads 6.3M rows into Postgres and takes a few minutes.
- PostgreSQL: `localhost:5432`

### 3. Verify the database

Expected: 6,362,620 transactions, 9,073,900 accounts, 8,213 fraud.

```bash
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT COUNT(*) FROM transaction_;"'
```

```bash
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT COUNT(*) FROM account;"'
```

```bash
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT COUNT(*) FROM transaction_ t WHERE t.is_fraud;"'
```

For an existing database created before dataset support, apply the migration
once after backing up the database:

```bash
docker compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/migrations/001_add_datasets.sql
```

This migration assigns existing transactions and runs to the built-in dataset.
Do not apply it to a fresh database: `db/init.sql` already creates and seeds
the dataset schema.

### 4. Training the models

This step needs PostgreSQL running. Python connects through the published host
port, reads transactions from PostgreSQL, and writes model artifacts and
`metrics.json` under `ml/models/`.

```bash
cd ml
uv sync
uv run --env-file=../.env train-models
```

Compose mounts `ml/models/` into the backend at `/models` as read-only. On
startup, the Go API discovers the artifact folders, registers their metadata
in PostgreSQL, and loads their ONNX sessions.

### 5. Build and start the current stack

The backend Dockerfile copies the ONNX Runtime library from the host build
context, so the library prerequisite above must be satisfied before this step.

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

PostgreSQL and the Go API are available in Compose. Redis is not currently
enabled. The API listens on `localhost:8080`; check it with:

```bash
curl http://localhost:8080/api/v1/ping
```

### 6. Run the frontend

```bash
cd frontend
npm install
npm run dev
```

Opens the dashboard at the URL Vite prints (usually
`http://localhost:5173`). Vite proxies `/api` to `localhost:8080`, so the
backend needs no CORS configuration.

| Page | Path |
| --- | --- |
| Run Predictions | `/` |
| Run History | `/runs` |
| Run Details | `/runs/:id` |
| Transactions | `/transactions` |
| Models | `/models` |

### Checks

```bash
(cd backend && go test ./...)
(cd frontend && npm run typecheck && npm run lint && npm run build)
```

The ONNX integration test is skipped unless both variables are set:

```bash
cd backend
ONNXRUNTIME_LIB="$PWD/runtime/linux-x64/libonnxruntime.so" \
ONNX_MODEL_PATH="$PWD/../ml/models/<artifact>/model.onnx" \
go test ./internal/onnx
```

### Stop and reset

```bash
docker compose down        # stop, keep data
docker compose down -v     # stop and wipe the database (re-runs init.sql next start)
```

## API reference

All routes are under `/api/v1`. Errors are JSON objects of the form
`{"error": "message"}`.

| Method and path | Purpose |
| --- | --- |
| `GET /ping` | Liveness check |
| `GET /models` | Loaded model artifacts and their training metrics |
| `GET /datasets` | Built-in and uploaded datasets |
| `POST /datasets` | Upload a PaySim CSV (multipart field `file`) |
| `GET /datasets/{id}/transactions` | Paginated transactions of a dataset |
| `POST /runs` | Start a batch prediction run |
| `GET /runs` | Paginated run history, newest first |
| `GET /runs/{id}` | Status and metrics of one run |
| `GET /runs/{id}/events` | Live run status (Server-Sent Events) |
| `GET /runs/{id}/predictions` | Paginated predictions of a run |

### Pagination and filters

List routes for transactions, runs and predictions take `skip` (default 0) and
`limit` (default 20, maximum 100).

| Route | Filter | Values |
| --- | --- | --- |
| transactions | `type_name` | `CASH_IN`, `CASH_OUT`, `DEBIT`, `PAYMENT`, `TRANSFER` |
| transactions | `is_fraud` | `true`, `false` |
| predictions | `is_flagged` | `true`, `false` (the model's flag for that run) |

### Upload a dataset

```bash
curl http://localhost:8080/api/v1/datasets \
  -F file=@data/raw/PS_log_head_100k.csv
```

The header must be exactly, in this order:

```text
step,type,amount,nameOrig,oldbalanceOrg,newbalanceOrig,nameDest,oldbalanceDest,newbalanceDest,isFraud,isFlaggedFraud
```

Uploads are limited to 50 MiB. The API validates the whole file before
importing it in one transaction, so one invalid row rejects the upload. The raw
file is not kept, `isFlaggedFraud` is validated but not stored, and each
successful upload is a reusable dataset.

### Start a run

`artifact_id` and `dataset_id` are required. `threshold` is optional, between 0
and 1, default 0.5. The IDs come from `GET /models` and `GET /datasets`.

```bash
curl -i http://localhost:8080/api/v1/runs \
  -H 'Content-Type: application/json' \
  --data-raw '{"artifact_id":1,"dataset_id":1,"threshold":0.5}'
```

The API answers `202 Accepted` with `{"run_id": n}` and processes the run in the
background.

### Follow a run

```bash
curl -N http://localhost:8080/api/v1/runs/1/events
```

The stream sends a `run-status` event with the current status at once, another
on each update, and closes when the run is `completed` or `failed`.

### Rate limit

Each client IP may send 3 requests per second to the API (burst 3). Further
requests get `429` with `Retry-After: 1`; the dashboard retries them. Static
files served by Nginx are not limited.

The IP comes from the `X-Real-IP` header, which Nginx sets, and otherwise from
the connection. In development, all clients behind the Vite proxy share one
limit. With rootless Docker, Nginx may see only the Docker gateway address, so
clients can share a limit there too. In development the header can be forged,
because the API port is published.

## Production

The production Compose file adds a `frontend` container: the dashboard is built
with Node.js in a first image stage, and Nginx serves the static files and
forwards `/api` to the backend.

Complete steps 1 and 4 first (`.env`, the ONNX Runtime library and trained
models). Node.js is not needed on the host.

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up --build -d
```

Open `http://localhost:8080`. Set `HTTP_PORT` in `.env` to use another port.
Rootless Docker cannot bind ports below 1024 by default.

| Service | Reachable from the host |
| --- | --- |
| `frontend` (Nginx) | yes, `HTTP_PORT` (default 8080) |
| `backend` | no |
| `postgres` | no |

Training connects to PostgreSQL from the host, so run it with the development
file. Both setups use the same database volume.

Nginx accepts request bodies up to 51 MiB, just above the API's upload cap, and
waits up to 300 seconds for a response so that large imports can finish.

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml logs -f
docker compose -f docker-compose.yml -f docker-compose.prod.yml down
```

If Nginx answers `502` after the backend container was recreated on its own,
restart it: it resolves the backend's address only at startup.

To go back to development, add `--remove-orphans` to the development command.
It removes the Nginx container, which frees port 8080 for the API.

This setup has no TLS and no authentication, so do not expose it to the
internet.
