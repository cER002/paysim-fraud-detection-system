# PaySim Fraud Detection System

A dashboard that runs fraud-detection models over PaySim mobile-money
transactions stored in PostgreSQL, saves every prediction back to the database,
and compares the results with the ground truth.

The data flows in both directions between the database and the model:
transactions are read in bounded pages, scored with ONNX Runtime, and the
predictions and run metrics are written back.

Repository: https://github.com/cER002/paysim-fraud-detection-system

## Features

- Browse transactions page by page, filtered by type and fraud label.
- Start a batch prediction run on the built-in dataset or an uploaded PaySim
  CSV, with a chosen model and decision threshold.
- Follow a run's status live.
- Review past runs: accuracy, precision, recall and F1, plus each prediction
  with its confidence next to the true label, filterable by the model's flag.
- Compare the training metrics of the loaded models.

## Stack

| Part | Technology |
| --- | --- |
| Database | PostgreSQL 18 |
| Backend | Go REST API, `onnxruntime-go` |
| Frontend | React, Vite, shadcn/ui |
| Training | Python, scikit-learn, exported to ONNX |
| Web server | Nginx (production) |
| Containers | Docker Compose |

## Quick start

You need Docker with Compose, Node.js 24, [`uv`](https://docs.astral.sh/uv/),
the [PaySim CSV](https://www.kaggle.com/datasets/ealaxi/paysim1) saved as
`data/raw/PS_log.csv`, and the [ONNX Runtime 1.31.0 library](https://github.com/microsoft/onnxruntime/releases/download/v1.31.0/onnxruntime-linux-x64-1.31.0.tgz) at
`backend/runtime/linux-x64/libonnxruntime.so`.

```bash
cp .env.example .env      # fill in the values; DB_HOST=localhost, DB_PORT=5432

# database (the first start loads 6.3M rows)
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres

# train the models (after the load has finished)
(cd ml && uv sync && uv run --env-file=../.env train-models)

# API on :8080
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build

# dashboard on :5173 (second terminal)
(cd frontend && npm install && npm run dev)
```

See [docs/setup.md](docs/setup.md) for the full steps and the API reference.

## Production-style run

Nginx serves the built dashboard and forwards `/api` to the Go API. Only Nginx
publishes a port, and Node.js is not needed on the host.

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up --build -d
```

Open `http://localhost:8080`. The models and the ONNX Runtime library must be in
place first; see [Production](docs/setup.md#production).

## Repository layout

| Path | Contents |
| --- | --- |
| `backend/` | Go API, database queries, ONNX inference, batch runner |
| `frontend/` | React dashboard |
| `ml/` | Training and ONNX export |
| `db/` | Schema and seed |
| `docs/` | Assignment documentation |

## Documentation

- [Setup and API reference](docs/setup.md)
- [Architecture](docs/architecture.md)
- [Database design](docs/database.md)
- [Design decisions](docs/decisions.md)
- [Results and measurements](docs/results.md)

## Limitations

- The production setup serves plain HTTP; TLS is not configured.
- No authentication.
- PaySim is synthetic data, so the metrics say nothing about real-world fraud.
