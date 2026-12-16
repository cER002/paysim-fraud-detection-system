# Architecture

The system integrates PostgreSQL, a Go API, ONNX model artifacts, and a React
dashboard. Python is used offline to train and evaluate models from data read
from PostgreSQL. It writes an ONNX artifact and a `metrics.json` file for each
trained model. The Go backend registers artifact metadata in `model_artifact`,
reads transactions from PostgreSQL in bounded batches, runs inference, and
persists each execution in `model_run` with per-transaction predictions.

```mermaid
flowchart LR
    Browser[Analyst browser] -->|HTTP| Vite[React + Vite dev server<br/>host process]
    Vite -->|proxies /api: REST,<br/>CSV upload, SSE| API
    Trainer[Python training script<br/>host process] -->|SQL read| PG
    Trainer -->|writes artifacts| Artifacts[(ml/models on host)]

    subgraph Compose[Docker Compose]
        subgraph BackendContainer[Backend container]
            API[Go API]
            ORT[ONNX Runtime native library<br/>copied into image]
            MountedModel[ONNX model<br/>read-only mount at /models]
            API -->|inference| ORT
            ORT --> MountedModel
        end
        subgraph PostgreSQLContainer[PostgreSQL container]
            PG[(PostgreSQL database)]
        end
    end

    API -->|SQL read/write| PG
    Artifacts -->|bind mount, read-only| MountedModel
```

The diagram above shows development. In production, an Nginx container takes the
place of the Vite dev server and is the only service that publishes a port:

```mermaid
flowchart LR
    Browser[Analyst browser] -->|HTTP :8080| Nginx

    subgraph Compose[Docker Compose]
        Nginx[Nginx container<br/>built React files] -->|proxies /api| API[Go API container]
        API -->|SQL read/write| PG[(PostgreSQL container)]
    end
```

## Backend packages

`cmd/api` only reads the configuration, wires the parts together and shuts them
down. Everything else is under `internal/`.

| Package | Responsibility |
| --- | --- |
| `api` | HTTP: routes, middleware, rate limit, JSON handlers, run status stream |
| `prediction` | Chunked batch prediction job |
| `database` | SQL and the dataset import transaction |
| `paysim` | PaySim CSV parser and transaction type codes; no SQL |
| `onnx` | ONNX Runtime setup and model sessions |
| `registry` | Registers and loads the models in `/models` at startup |

Arrows point from a package to the packages it imports:

```mermaid
flowchart TD
    main[cmd/api] --> api
    main --> registry
    main --> database
    main --> onnx
    api --> registry
    api --> prediction
    api --> database
    api --> paysim
    prediction --> database
    prediction --> onnx
    registry --> database
    registry --> onnx
    database --> paysim
```

### Dataset-scoped prediction flow

```mermaid
sequenceDiagram
    actor User
    participant UI as React dashboard
    participant API as Go API
    participant DB as PostgreSQL
    participant Model as ONNX Runtime
    User->>UI: Choose built-in dataset or upload CSV
    UI->>API: GET /api/v1/datasets or POST /api/v1/datasets (multipart file)
    API->>DB: Validate and atomically store parsed rows + dataset metadata
    API-->>UI: Dataset ID and metadata
    User->>UI: Select model, dataset, threshold#59; press Start
    UI->>API: POST /api/v1/runs (artifact_id, dataset_id, threshold)
    API-->>UI: 202 Accepted + run_id
    UI->>API: GET /api/v1/runs/{id}/events (status stream)
    loop bounded pages
        API->>DB: Read next transactions scoped to dataset_id
        API->>Model: Infer page
        API->>DB: Save predictions for run_id
    end
    API->>DB: Complete run and compute metrics against dataset ground truth
    API-->>UI: run-status events until completed or failed
```

## Deployment

The backend image contains the Go executable and the ONNX Runtime library.
Trained models are mounted into it read-only.

- **Development** (`docker-compose.dev.yml`): PostgreSQL and the backend run in
  containers and publish their ports. The training script and Vite server run
  as host processes.
- **Production** (`docker-compose.prod.yml`): an Nginx container serves the
  built dashboard and proxies `/api` to the backend. Only Nginx publishes a
  port.

Because the browser talks to one origin in both setups, the backend needs no
CORS configuration. TLS is not configured.
