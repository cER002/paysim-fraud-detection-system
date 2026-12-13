# Architecture

## Architecture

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
    User->>UI: Select model, dataset, threshold; press Start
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

## Current implementation status

- **PostgreSQL:** Compose starts PostgreSQL. [`../db/init.sql`](../db/init.sql)
  creates the schema and loads the PaySim CSV through a staging table. Trained
  model metadata belongs in `model_artifact`; each execution belongs in
  `model_run`, with per-transaction rows in `prediction`.
- **Training:** [`../ml/src/paysim_ml/`](../ml/src/paysim_ml/) reads training
  data from PostgreSQL, trains the classifiers, and exports ONNX models and
  metrics. Generated artifacts are ignored by Git.
- **Go backend:** The API initializes ONNX Runtime, discovers and eagerly loads
  model artifacts, serves REST endpoints, reads transactions in bounded
  batches, and saves predictions and run metrics to PostgreSQL. Prediction
  runs can select an artifact and decision threshold. The server drains HTTP
  handlers and waits for active prediction jobs during graceful shutdown.
- **Frontend:** React/Vite has the Run Predictions, Run History, Run Details,
  Transactions and Models pages. Run Predictions and Run History follow run
  status live; Run Details does not update by itself yet.
- **Rate limit:** The API keeps an in-memory token bucket per client IP.
- **Redis:** Redis is not currently enabled in Compose and is not integrated
  into the application.

The Mermaid diagram above is the current architecture reference. The image in
`diagrams/architecture_diagram.png` is an earlier proposal snapshot and is not
the source of truth for container boundaries or implementation status.
The database-to-model-to-database prediction flow, including reusable
dataset-scoped runs, is implemented end to end. Remaining work includes live
updates on Run Details, a recent-runs table and stress testing.

## Deployment

Docker Compose is an orchestrator, not a container. It creates the containers
and connects them through a bridge network. The backend container contains the
Go executable and native ONNX Runtime library; the trained ONNX model directory
is mounted into it read-only.

- **Development** (`docker-compose.dev.yml`): PostgreSQL and the backend run in
  containers and publish their ports. The training script and Vite server run
  as host processes.
- **Production** (`docker-compose.prod.yml`): an Nginx container serves the
  built dashboard and proxies `/api` to the backend. Only Nginx publishes a
  port.

Because the browser talks to one origin in both setups, the backend needs no
CORS configuration. TLS is not configured.
