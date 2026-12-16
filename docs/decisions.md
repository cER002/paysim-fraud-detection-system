# Decisions

## 1. Server-side COPY with volume mount

Date: 2026-10-09\
Status: accepted

- **Context:** Need to load 6.3M lines; row-by-row INSERT is too slow
- **Decision:** use `COPY ... FROM ... WITH` on server side, mount `./data/raw read-only` into the container at `/data/raw`.
- **Consequences:** Very fast bulk loads on first start-ups; the file must exist on server's filesystem.

## 2. No separate table for models

Date: 2026-11-13\
Status: superseded by [decision #21](#21-separate-model-artifacts-from-prediction-runs)

- **Context:** ER draft had a MODEL with composite PK (model_id, model_type), which seemed a little too redundant.
- **Decision:** Store `model_type` in `MODEL_RUN` table as a TEXT column.
- **Consequences:** The type string repeats on every run with same model type (minor redundancy); one fewer table and join. in the case `model_type` needs its own attributes supersede this decision
- **Alternatives:** Separate MODEL table

## 3. BIGSERIAL for transaction_id

Date: 2026-11-16\
Status: accepted

- **Context:** INT caps at 2.1B-ish and the CSV had no id, so the DB needs to generate one.
- **Decision:** use BIGSERIAL type.
- **Consequences:** 8 bytes per ID; FK columns need to be BIGINT; gaps in the ids are normal.

## 4. Load CSV through a staging table

Date: 2026-11-16\
Status: accepted

- **Context:** CSV shape (names, 0/1 flags) doesn't match the schema (FK's, BOOLEAN's)
- **Decision:** COPY raw into staging, then transform with `INSERT ... SELECT ...`, then drop the table.
- **Consequences:** Loading and validation are separate; costs an extra transform and temporary extra disk space

## 5. Make staging UNLOGGED

Date: 2026-11-16\
Status: accepted

- **Context:** Staging data is disposable and reloadable from CSV.
- **Desicion:** keep the staging table unlogged (skips WAL)
- **Consequences:** Faster writes to staging, data will be lost on crash which is acceptable.

## 6. shadcn/ui instead of Tremor for the frontend

Date: 2026-11-17\
Status: accepted

- **Context:** Initially started with Tremor for dashboard components
- **Decision:** Switched to shadcn/ui
- **Consequences:** shadcn/ui is more active project with active support for React + Vite framework

## 7. Connectorx database connection driver for python

Date: 2026-11-18\
Status: accepted

- **Context:** There are 2 available packages for `polars.read_database_uri()` function `connectorx` and `ADBC`.
- **Decision:** Chose `connectorx` as it's more mature and supports more databases.
- **Consequences:** Less friction on developing the ML pipeline.

## 8. Limiting feature selection for ML models

Date: 2026-11-19\
Status: accepted

- **Context:** There are at least 5 features that could be used for the model training `*_new`, `*_old`, and `amount`.
- **Decision:** Train two models one without `*_new` values (corresponding to before the transaction) and one with them (correspnding to after the transaction).
- **Consequences:** Training one more model and extra observation in their results.

## 9. Defer committing trained models while they are changing

Date: 2026-11-19\
Status: accepted

- **Context:** Each training run produces binary `.onnx` files, and retraining can change them. The backend needs a selected artifact at runtime, but changing binaries are difficult to review as source diffs.
- **Decision:** Keep `ml/models/` ignored during active development and share it with the backend through a read-only bind mount (`ml/models:/models:ro`). Models are not committed for the hand-in either.
- **Consequences:** A fresh clone must train the models or receive the files separately. Document their provenance and metadata because the binary content is not human-readable in a code diff.
- **Alternatives:** Commit every training run (rejected: adds changing binaries to history). Commit only selected final artifacts (dropped: training reproduces them). An ML container in Compose (rejected: another image to maintain).

## 10. Sample with BERNOULLI and a fixed seed

Date: 2026-11-20\
Status: accepted

- **Context:** 6.3M rows is too heavy for model exploration, and fraud is only 0.13% of rows.
- **Decision:** Sample in SQL with `TABLESAMPLE BERNOULLI(p) REPEATABLE(seed)`.
- **Consequences:** Row-level sampling keeps the fraud rate close to the full table (2% sample: 179 fraud rows, 0.141%; 10%: 874, 0.138%). The seed makes runs reproducible. Fraud counts are random, so small samples are noisy.
- **Alternatives:** `SYSTEM` (page-level, clumps rows and makes fraud counts erratic), `LIMIT` (biased toward early steps).

## 11. Time-based split on step

Date: 2026-11-25\
Status: accepted

- **Context:** Transactions are ordered in time, and a random split would train on the future.
- **Decision:** Cut at the 0.8 quantile of `step`. Train is at or below the cut, test is above it.
- **Consequences:** No step appears on both sides. Fraud rate differs between parts (2% sample: train 0.07%, test 0.36%), so test precision looks better than it would on the real distribution.
- **Alternatives:** sklearn's random `train_test_split` (leaks time), or `shuffle=False` (cuts by row position and can split a step).

## 12. Predict from pre-transaction information only

Date: 2026-11-25\
Status: accepted

- **Context:** `origin_balance_new` and `destination_balance_new` are outcomes of the transaction, and they reveal the label.
- **Decision:** The clean feature set is type, amount, and both old balances. The new balances are only used in a leaky comparison run.
- **Consequences:** Honest metrics, probably lower than a leaky model. The gap between the two runs demonstrates leakage in the report.
- **Alternatives:** Using all balance.

## 13. Categorical encoding inside the sklearn pipeline

Date: 2026-11-25\
Status: accepted

> [!NOTE]
> Implemented in train.py

- **Context:** The Go backend should send the transaction type as plain text.
- **Decision:** One-hot encoding lives in the sklearn pipeline and is exported to ONNX with the model.
- **Consequences:** No duplicate encoding logic in Go. String inputs through ONNX must be tested early.
- **Alternatives:** Encode in Polars and reproduce the column order in Go.

## 14. Keep the main results as columns, put the rest in JSON

Date: 2026-11-25\
Status: superseded by [decision #21](#21-separate-model-artifacts-from-prediction-runs)

- **Context:** Each model run has many details: settings, sample size, seed, scores. One column per detail would make `model_run` very wide.
- **Decision:** Keep the important results as columns (precision, recall, F1, PR-AUC, threshold, file path). Put the other settings in the `model_parameters` JSON column.
- **Consequences:** The table stays small and easy to read. Adding a new setting later needs no schema change. Settings inside JSON are a bit harder to filter on.
- **Alternatives:** One column for every setting (rejected: too wide, and changes the schema every time).

## 15. Use a balanced random forest

Date: 2026-11-25\
Status: accepted

- **Context:** Compared several models on a sample. Accuracy was useless because 99.9% of transactions are not fraud, so I compared precision, recall and PR-AUC on the fraud class.
- **Decision:** Random forest with balanced class weights. ExtraTrees is trained next to it as a comparison.
- **Consequences:** Good precision, moderate recall. Exports to ONNX. The decision threshold can be lowered later to catch more fraud.
- **Alternatives:** Single decision tree (worse PR-AUC), GaussianNB (flags almost everything, precision 0.008).

## 16. One folder per training run, with metrics.json next to the model

Date: 2026-11-25\
Status: superseded by [decision #21](#21-separate-model-artifacts-from-prediction-runs)

- **Context:** The Go backend needs the model file and its scores. The run's database id doesn't exist until Go inserts the row.
- **Decision:** Python writes `models/<date>_<model>_<features>/` with `model.onnx` and `metrics.json`. The JSON keys match the `model_run` columns, so Go can insert them directly.
- **Consequences:** Files and scores always travel together. Nothing is overwritten between runs.
- **Alternatives:** Python writing to the database itself (rejected: Python stays read-only).

## 17. Debian-based backend image instead of Alpine

Date: 2026-11-27\
Status: accepted

- **Context:** The Go backend runs the model through ONNX Runtime. Its prebuilt library is made for glibc, and Alpine uses musl, which can cause unexpected problems.
- **Decision:** Build on `golang:1.27-trixie` and run on `debian:trixie-slim`, both the same Debian release.
- **Consequences:** The library loads without extra setup (checked with `ldd`: nothing missing). The image is bigger than an Alpine one: 160 MB on disk, 42 MB compressed. The runtime image has a shell, which helps debugging.
- **Alternatives:** Alpine (rejected: musl).

## 18. ONNX Runtime library copied from the repo folder, version pinned

Date: 2026-11-27\
Status: accepted

- **Context:** The Go wrapper is built for ONNX Runtime 1.31.0, and the Python package in the ML folder is 1.32.0. A mismatch can fail in confusing ways.
- **Decision:** Provide `libonnxruntime.so` at `backend/runtime/linux-x64/` and copy it into the image. Its path is given by the `ONNXRUNTIME_LIB` environment variable.
- **Consequences:** The library is not committed; a fresh clone must [download it](https://github.com/microsoft/onnxruntime/releases/download/v1.31.0/onnxruntime-linux-x64-1.31.0.tgz) before building the backend image. The Docker build does not download it.
- **Alternatives:** Downloading it during the Docker build (rejected: depends on GitHub being available). Using the Python package's copy (rejected: ties the backend to the ML folder).

## 19. Python only reads the database, Go writes the results

Date: 2026-11-27\
Status: superseded by [decision #21](#21-separate-model-artifacts-from-prediction-runs)

- **Context:** The project needs model results saved in the database. Training happens in Python, and predictions happen in the Go backend.
- **Decision:** Python reads training data and writes `model.onnx` and `metrics.json` to a folder. Go reads those files and persists prediction results.
- **Consequences:** Python needs no write connection or database driver. [Decision 21](#21-separate-model-artifacts-from-prediction-runs) clarifies that artifact metadata is registered in `model_artifact`, while executions and results belong in `model_run` and `prediction`.
- **Alternatives:** Python writing results directly (rejected: more code and a second place that touches the schema). Python uses the CSV file only (rejected: in favor of using the database itself)

## 20. The user chooses the decision threshold before a batch run

Date: 2026-11-27\
Status: accepted

- **Context:** The model gives a fraud score, and the threshold decides which scores are flagged. A lower threshold catches more fraud but raises more false alarms.
- **Decision:** The create-run API accepts an optional threshold, defaults it to 0.5, and stores it in `model_run.decision_threshold`. The frontend will let the user choose this value before starting a batch run.
- **Consequences:** Precision and recall must be computed after the run, from `prediction` joined with `is_fraud`, because they depend on the threshold.
- **Alternatives:** A fixed 0.5 (simpler, but gives the user no control).

## 21. Separate model artifacts from prediction runs

Date: 2026-11-30\
Status: accepted

- **Context:** A trained model artifact exists independently of any prediction execution. The same artifact may be used for multiple runs, including runs with different decision thresholds.
- **Decision:** Store each trained artifact and its `metrics.json` metadata once in `model_artifact`. Store each batch prediction execution in `model_run`, referencing its artifact. Store each transaction result in `prediction`, keyed by `(run_id, transaction_id)`.
- **Consequences:** The same model can score the same transaction in different runs; each run gets a separate prediction record. A transaction can appear only once within a particular run because of the composite primary key. Training metrics belong to `model_artifact`; batch-run metrics belong to `model_run`.
- **Alternatives:** Duplicate the artifact path and training metadata in every prediction run (rejected because it mixes two different lifecycles and repeats metadata).

## 22. Keep Go code grouped by application responsibility

Date: 2026-12-07\
Status: accepted

- **Context:** The database and ONNX files had grown difficult to navigate, and prediction orchestration coordinated persistence with inference.
- **Decision:** Split files by cohesive responsibility while keeping related code in the same Go package. Keep HTTP startup in `cmd/api`, prediction orchestration in `internal/prediction`, artifact/model loading in `internal/registry`, persistence in `internal/database`, and ONNX model operations separate from global runtime lifecycle.
- **Consequences:** Readers can locate workflow and resource ownership by responsibility without introducing an additional framework or public API surface. Go files in a package still share package scope and compile together.

## 23. Drain requests and prediction jobs before backend resource cleanup

Date: 2026-12-07\
Status: accepted

- **Context:** Active prediction jobs use PostgreSQL and ONNX model sessions; closing these resources when the process receives a termination signal could interrupt a run.
- **Decision:** On SIGINT or SIGTERM, shut down the HTTP server, wait for accepted prediction jobs, then close model sessions, ONNX Runtime, and the database pool. Keep `/api/v1/ping` as a liveness check; add a separate readiness mechanism only if deployment orchestration later needs one.
- **Consequences:** Shutdown waits for active work and can take as long as a prediction run. The container stop grace period must allow time for the expected workload. The ordering was manually verified with active sample runs.

## 24. Defer backend CORS for the planned same-origin deployment

Date: 2026-12-07\
Status: accepted

- **Context:** CORS is only needed when browser code calls an API on a different origin. The planned production setup uses Nginx to serve the frontend and proxy API requests on the same origin.
- **Decision:** Do not add backend CORS middleware now. Revisit if frontend development or deployment uses direct cross-origin API requests; if needed, implement it once at the router boundary with a narrow origin and method allowlist.
- **Consequences:** The production same-origin setup avoids unnecessary CORS configuration. During development, use a Vite proxy if direct browser requests otherwise cross origins.

## 25. Eagerly load registered model artifacts at API startup

Date: 2026-12-11\
Status: accepted

- **Context:** The dashboard selects among a small set of trained artifacts, and each prediction run needs a reusable ONNX session.
- **Decision:** Discover and load all registered artifacts during API startup; keep their sessions in the model registry keyed by artifact ID, and close sessions before destroying ONNX Runtime.
- **Consequences:** Run creation is straightforward and avoids lazy-cache synchronization/lifecycle complexity. Revisit if the catalog or memory footprint grows materially.
- **Alternatives:** Lazy loading with an eviction/cache policy (deferred because it adds complexity not justified for the current demo).

## 26. Persist uploaded PaySim data as reusable datasets

Date: 2026-12-11\
Status: accepted

- **Context:** CSV input must be usable by prediction runs and comparable against ground truth, without becoming a separate browser-only dataset.
- **Decision:** Require the supported PaySim CSV schema including `isFraud`; validate the complete upload, then atomically store parsed transactions and filename/row-count metadata in PostgreSQL. Cap uploads at 50 MiB, parse/write bounded batches, and do not retain the raw file. Runs store `dataset_id`.
- **Consequences:** A successful upload can be selected by later runs; a failed upload exposes no partial dataset.

## 27. Use a process-local per-IP API rate limit for the demo

Date: 2026-12-11\
Status: accepted; implemented 2026-12-13

- **Context:** Protect the single-instance demo API from accidental request bursts without introducing Redis or distributed infrastructure.
- **Decision:** Apply a global limit of 3 requests per second per client IP with burst capacity 3; return HTTP 429 and `Retry-After` when exceeded. The limiter is a token bucket per IP (`golang.org/x/time/rate`), and idle buckets are removed. The frontend's `requestJson` retries a 429 up to three times after the `Retry-After` delay.
- **Consequences:** Limits reset on process restart and are not shared across replicas. This is demo protection, not a distributed production limit. The IP is the `X-Real-IP` header when present (set by Nginx, see #29), otherwise the connection's remote address; `X-Forwarded-For` is ignored. Clients behind the Vite proxy or Docker's gateway still share one bucket. `EventSource` connections do not go through `requestJson` and are not retried by it.
- **Alternatives:** Shared Redis-backed limiting (deferred until multi-instance deployment is needed).

## 28. "Flagged" means the model's verdict, not PaySim's `isFlaggedFraud`

Date: 2026-12-12\
Status: accepted

- **Context:** Transaction browsing filters by fraud or flagged status. PaySim's dataset description says `isFlaggedFraud` marks attempts to transfer more than 200,000, but in our copy of the CSV only 16 rows are flagged while 409,110 transfers exceed that amount, so the column cannot be reproduced from the description.
- **Decision:** Ignore `isFlaggedFraud` (required in the CSV header, value not checked, not stored). The flagged filter uses `prediction.is_flagged` for a selected run.
- **Consequences:** No schema change or backfill. The flagged filter needs a run selection, and its result depends on that run's model and threshold.
- **Alternatives:** Storing the column (migration and import change for 16 rows); deriving it from `amount` (contradicts the data).

## 29. Serve production through Nginx on one origin

Date: 2026-12-13\
Status: accepted

- **Context:** The Vite dev server is not meant for serving a built application, and the API and database need not be reachable from outside.
- **Decision:** Build the dashboard in a Node.js stage and serve it from an unprivileged Nginx image that proxies `/api` to the backend. Only Nginx publishes a port (8080 by default). Nginx sets `X-Real-IP`, which the rate limiter uses as the client address.
- **Consequences:** No CORS is needed. The header can be trusted only while nothing but Nginx can reach the API; the development file publishes the API port, where it can be forged. TLS and authentication are not configured.
- **Alternatives:** Serving the static files from the Go API (one container fewer, but mixes static serving into the API).

## 30. Index transactions by dataset and ID

Date: 2026-12-13\
Status: accepted

- **Context:** The runner pages through one dataset with `dataset_id = $2 AND transaction_id > $1 ORDER BY transaction_id`. In the stress test, a 499,999-row upload took 182.8s, longer than the 6.3M-row built-in run. With stale statistics the planner estimated 1 row, used the `dataset_id` index, and read and sorted the rest of the dataset for every page.
- **Decision:** Replace the index on `(dataset_id)` with one on `(dataset_id, transaction_id)`, keeping the name `idx_transaction_dataset`.
- **Consequences:** The same run takes 12.7s, with identical metrics. The index is larger (225 MB with 7.5M rows, against 42 MB with 6.4M rows). Existing databases must rebuild it by hand, since `db/init.sql` runs only on a fresh volume.
- **Alternatives:** Running `ANALYZE` after each import (not tried; it would still depend on the planner's estimate).


## 31. Move HTTP and CSV code out of the command and database packages

Date: 2026-12-17\
Status: accepted

- **Context:** `cmd/api` mixed startup with routing, middleware, every handler, the rate limiter and the run status stream. The `database` package held the CSV parser next to the SQL, and the list of transaction types was written twice.
- **Decision:** Keep only configuration, wiring and shutdown in `cmd/api`. Put HTTP code in `internal/api`, split by resource, with `NewHandler` as its entry point. Put the CSV parser and the one list of transaction types in `internal/paysim`, which has no SQL. Refines #22.
- **Consequences:** URLs and JSON are unchanged; some error texts for bad parameters are now the same across handlers. The parser can be tested without a database. `database` still takes the connection pool as an argument to each function.
- **Alternatives:** Splitting `database` by table (more exports and imports for about 1,000 lines); a `Store` struct holding the pool (changes every query and caller for shorter calls only); service and repository interfaces (only one implementation each); the `golang-standards/project-layout` tree (not official and too large for this project).
