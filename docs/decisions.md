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
