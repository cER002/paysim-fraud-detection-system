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
    Vite -->|REST API, planned| API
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
- **Frontend:** React/Vite currently contains the starter scaffold; dashboard
  pages and API integration remain to be implemented.
- **Redis:** Redis is not currently enabled in Compose and is not integrated
  into the application.

The Mermaid diagram above is the current architecture reference. The image in
`diagrams/architecture_diagram.png` is an earlier proposal snapshot and is not
the source of truth for container boundaries or implementation status.
The database-to-model-to-database prediction flow is implemented in the Go
backend. The remaining major integration work is to build the frontend for
model selection, prediction runs, run history, and prediction results.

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
