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
enabled. The API listens on `localhost:8080` and provides:

- `GET /api/v1/ping` for a liveness check
- `GET /api/v1/models` for loaded model artifacts
- `GET /api/v1/datasets` to list the built-in and uploaded datasets
- `POST /api/v1/datasets` to upload a PaySim CSV as multipart field `file`
- `POST /api/v1/runs` to start a batch prediction run
- `GET /api/v1/runs` and `GET /api/v1/runs/{id}` for run history and status
- `GET /api/v1/runs/{id}/predictions` for paginated transaction predictions

CSV uploads are limited to 50 MiB and must use the supported PaySim header and
include ground-truth fraud labels. The API validates the whole CSV before
importing its parsed rows into PostgreSQL; it does not retain the raw upload.
Each successful upload is reusable as a dataset.

The create-run request requires `artifact_id` and `dataset_id`, plus an
optional `threshold` between 0 and 1; the default threshold is 0.5. Use the
built-in dataset ID returned by `GET /api/v1/datasets` for sample transactions:

```bash
curl -i http://localhost:8080/api/v1/runs \
  -H 'Content-Type: application/json' \
  --data-raw '{"artifact_id":1,"dataset_id":1,"threshold":0.5}'
```

### 6. Run the frontend

```bash
cd frontend
npm install
npm run dev
```

Opens the dashboard at the URL Vite prints (usually
`http://localhost:5173`).

### Stop and reset

```bash
docker compose down        # stop, keep data
docker compose down -v     # stop and wipe the database (re-runs init.sql next start)
```

## Production

Not ready: the production frontend container and Nginx reverse-proxy
configuration are still to be implemented. The backend API and model inference
flow are available in development.
