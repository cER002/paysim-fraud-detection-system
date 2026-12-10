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
    Vite -->|REST API| API
    Trainer[Python training script<br/>host process] -->|SQL read| PG
    Trainer -->|writes artifacts| Artifacts[(ml/models on host)]
    Browser -->|multipart PaySim CSV| API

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
    loop bounded pages
        API->>DB: Read next transactions scoped to dataset_id
        API->>Model: Infer page
        API->>DB: Save predictions for run_id
    end
    API->>DB: Complete run and compute metrics against dataset ground truth
    UI->>API: Subscribe to run status events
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
- **Frontend:** React/Vite includes Run Predictions and Run History, shared
  shell/UI primitives, and run status streaming. Run Details and Models remain
  placeholders. Dataset TypeScript/API integration and the source selector are
  still in progress.
- **Redis:** Redis is not currently enabled in Compose and is not integrated
  into the application.

The Mermaid diagram above is the current architecture reference. The image in
`diagrams/architecture_diagram.png` is an earlier proposal snapshot and is not
the source of truth for container boundaries or implementation status.
The database-to-model-to-database prediction flow, including reusable
dataset-scoped runs, is implemented in the Go backend. Remaining work includes
finishing dataset UI integration, Run Details and Models, API rate limiting,
and end-to-end verification.

## Deployment

Docker Compose is an orchestrator, not a container. It creates separate
containers for PostgreSQL and the Go backend, connected through a bridge
network. The backend container contains the Go executable and native ONNX
Runtime library; the trained ONNX model directory is mounted into it read-only.
In development, the Python training script and Vite server run as host
processes, not Compose containers; PostgreSQL publishes its port for host-side
development tools. The production frontend and Nginx reverse-proxy
configuration remain to be added. Backend CORS is intentionally deferred; a
same-origin production setup through Nginx should not require it.
