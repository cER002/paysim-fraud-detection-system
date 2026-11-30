# Architecture

## Target architecture

The system integrates PostgreSQL, a Go API, ONNX model artifacts, and a React
dashboard. Python is used offline to train and evaluate models from data read
from PostgreSQL. It writes an ONNX artifact and a `metrics.json` file for each
trained model. The Go backend is intended to register artifact metadata in
`model_artifact`, read transactions from PostgreSQL in bounded batches, run
inference, and persist each execution in `model_run` with per-transaction
predictions.

```mermaid
flowchart LR
    Browser[Analyst browser] -->|HTTP| Vite[React + Vite dev server<br/>host process]
    Vite -->|REST API, planned| API
    Trainer[Python training script<br/>host process] -->|SQL read| PG
    Trainer -->|writes artifacts| Artifacts[(ml/models on host)]

    subgraph Compose[Docker Compose]
        subgraph BackendContainer[Backend container]
            API[Go API<br/>planned]
            ORT[ONNX Runtime native library<br/>copied into image]
            MountedModel[ONNX model<br/>read-only mount at /models]
            API -->|inference, planned| ORT
            ORT --> MountedModel
        end
        subgraph PostgreSQLContainer[PostgreSQL container]
            PG[(PostgreSQL database)]
        end
        subgraph RedisContainer[Redis container]
            Redis[(Redis service<br/>not integrated)]
        end
    end

    API -->|SQL read/write, planned| PG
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
- **Go backend:** The Docker image includes the native ONNX Runtime library,
  and Compose mounts `ml/models/` read-only at `/models`. The current Go
  `main` is still a stub; it does not yet initialize ONNX Runtime, load model
  metadata, expose REST endpoints, query transactions, or persist predictions.
- **Frontend:** React/Vite currently contains the starter scaffold; dashboard
  pages and API integration are planned.
- **Redis:** Compose defines the service, but application integration is
  deferred.

The Mermaid diagram above is the current architecture reference. The image in
`diagrams/architecture_diagram.png` is an earlier proposal snapshot and is not
the source of truth for container boundaries or implementation status.
The main assignment requirement still to complete is the database-to-model-to-
database prediction flow: fetch rows from PostgreSQL, score them, save run and
prediction records, and show results through the frontend.

## Deployment

Docker Compose is an orchestrator, not a container. It creates separate
containers for PostgreSQL, Redis, and the Go backend, connected through a
bridge network. The backend container contains the Go executable and native
ONNX Runtime library; the trained ONNX model directory is mounted into it
read-only. In development, the Python training script and Vite server run as
host processes, not Compose containers, and connect to PostgreSQL through its
published host port. The production override is incomplete because there is no
production frontend service and the backend API is not implemented.