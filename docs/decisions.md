# Decisions

## 1. Server-side COPY with volume mount

Date: 2026-10-09\
Status: accepted

- **Context:** Need to load 6.3M lines; row-by-row INSERT is too slow
- **Decision:** use `COPY ... FROM ... WITH` on server side, mount `./data/raw read-only` into the container at `/data/raw`.
- **Consequences:** Very fast bulk loads on first start-ups; the file must exist on server's filesystem.

## 2. No separate table for models

Date: 2026-11-13\
Status: accepted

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

## 9. Keep trained models out of git

Date: 2026-11-19\
Status: accepted

- **Context:** Each training run produces a binary `.onnx` file, and retraining replaces it. The Go backend loads the model at runtime to run predictions, so it needs access to the file, but the file doesn't belong in the source history.
- **Decision:** Keep `ml/models/` out of version control and share it with the backend through a read-only bind mount (`ml/models:/models:ro`). The backend only consumes the model, so it never writes to it.
- **Consequences:** Avoids binary files in git history. A fresh clone has no model until one is trained, so `setup.md` includes a "train first" step (an example model may be committed near the end for the demo). Old models can't be recovered from git, so a model is recreated from the training code, the fixed seed and the data in the database.
- **Alternatives:** Committing the models (rejected, bloats history with every retrain). An ML container in Compose (rejected, another image to maintain).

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
Status: accepted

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
Status: accepted

- **Context:** The Go backend needs the model file and its scores. The run's database id doesn't exist until Go inserts the row.
- **Decision:** Python writes `models/<date>_<model>_<features>/` with `model.onnx` and `metrics.json`. The JSON keys match the `model_run` columns, so Go can insert them directly.
- **Consequences:** Files and scores always travel together. Nothing is overwritten between runs.
- **Alternatives:** Python writing to the database itself (rejected: Python stays read-only).
