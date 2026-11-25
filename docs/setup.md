# Setup

## Stack

| Part | Technology | Version |
| --- | --- | --- |
| Database | PostgreSQL | 18.x.x (postgres:18-alpine) |
| Backend | Golang | 1.27.x (golang:1.27-alpine) |
| Frontend | React + Node + Vite | ^19.3.1 + v24.21.0 (lts-latest) + ^8 |
| ML | Python + Scikit-learn + ONNX + uv | >=3.11.0 + >=1.9.1 + >=1.23.2 + 0.13.7 |
| Containerization | Docker | 29.9.3, build 5457199aa5 |
| Orchestration | Docker Compose | 5.7.0 |
| Caching | Redis (currently deferred) | 8.x.x (redis:8-alpine) |

## Requirements

- Docker and Docker Compose
- Node.js (frontend), `uv` and Python 3.11 (ML, dev only)
- PaySim CSV from Kaggle, saved as `data/raw/PS_log.csv`

### 1. Configure

```bash
cp .env.example .env    # set POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB
```

### 2. Start the stack (development)

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up
```

- The first start loads 6.3M rows into Postgres and takes a few minutes.
- Backend: `localhost:8080`, Postgres: `localhost:5432`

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

Needs step 2 running, since Python connects through the published port.

```bash
cd ml && uv sync
uv run --env-file=../.env train-models
```

Writes `ml/models/<date>_<model>_clean/model.onnx` and `metrics.json`.
The backend mounts this folder read-only.

Writes the model to `ml/models/`, which the backend mounts read-only.

### 5. Run the frontend

```bash
cd frontend && npm install && npm run dev
```

Opens at the URL Vite prints (usually `http://localhost:5173`).

### Stop and reset

```bash
docker compose down        # stop, keep data
docker compose down -v     # stop and wipe the database (re-runs init.sql next start)
```

## Production

TODO: not ready (no frontend container yet).
