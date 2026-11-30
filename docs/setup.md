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
| Caching | Redis (currently deferred) | 8.x.x (redis:8-alpine) |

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

Start PostgreSQL first; the backend currently has no API implementation and
training requires a running database:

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

### 4. Training the models

This step needs PostgreSQL running. Python connects through the published host
port, reads transactions from PostgreSQL, and writes model artifacts and
`metrics.json` under `ml/models/`.

```bash
cd ml
uv sync
uv run --env-file=../.env train-models
```

Compose mounts `ml/models/` into the backend at `/models` as read-only. The Go
API does not yet load these artifacts; model loading and batch prediction are
planned backend work.

### 5. Build and start the current stack

The backend Dockerfile copies the ONNX Runtime library from the host build
context, so the library prerequisite above must be satisfied before this step.

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

PostgreSQL and Redis are available in Compose. The backend container currently
runs a stub `main` and does not yet serve the documented future REST API at
`localhost:8080`. Redis is present in Compose but is not integrated into the
application.

### 6. Run the frontend

```bash
cd frontend
npm install
npm run dev
```

Opens the frontend scaffold at the URL Vite prints (usually
`http://localhost:5173`). Dashboard/API integration is not implemented yet.

### Stop and reset

```bash
docker compose down        # stop, keep data
docker compose down -v     # stop and wipe the database (re-runs init.sql next start)
```

## Production

Not ready: there is no production frontend container, and the backend API and
model inference flow are not implemented yet.
