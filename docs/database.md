# Database

## Entity-Relationship Diagram

```mermaid
erDiagram
    TRANSACTION_TYPE ||--o{ TRANSACTION_ : classifies
    ACCOUNT ||--o{ TRANSACTION_ : originates
    ACCOUNT ||--o{ TRANSACTION_ : receives
    DATASET ||--o{ TRANSACTION_ : contains
    DATASET ||--o{ MODEL_RUN : selected_for
    MODEL_ARTIFACT ||--o{ MODEL_RUN : selected_for
    MODEL_RUN ||--o{ PREDICTION : produces
    TRANSACTION_ ||--o{ PREDICTION : has_prediction

    TRANSACTION_TYPE {
        INT type_code PK
        TEXT type_name UK
    }

    ACCOUNT {
        TEXT account_id PK
    }

    TRANSACTION_ {
        BIGINT transaction_id PK
        BIGINT dataset_id FK
        INT type_code FK
        TEXT origin_account_id FK
        NUMERIC origin_balance_old
        NUMERIC origin_balance_new
        TEXT destination_account_id FK
        NUMERIC destination_balance_old
        NUMERIC destination_balance_new
        NUMERIC amount
        INT step
        BOOLEAN is_fraud
    }

    MODEL_ARTIFACT {
        BIGINT artifact_id PK
        TEXT artifact_path UK
        TEXT model_type
        JSONB model_parameters
        TEXT feature_set
        REAL model_accuracy
        REAL model_precision
        REAL model_recall
        REAL model_f1
        REAL model_pr_auc
        TIMESTAMPTZ trained_at
    }

    MODEL_RUN {
        BIGINT run_id PK
        BIGINT artifact_id FK
        BIGINT dataset_id FK
        REAL decision_threshold
        TEXT status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ started_at
        TIMESTAMPTZ completed_at
        REAL model_accuracy
        REAL model_precision
        REAL model_recall
        REAL model_f1
        REAL model_pr_auc
    }

    DATASET {
        BIGINT dataset_id PK
        TEXT dataset_name
        TEXT source_type
        TEXT original_filename
        BIGINT row_count
        TIMESTAMPTZ created_at
    }

    PREDICTION {
        BIGINT run_id PK, FK
        BIGINT transaction_id PK, FK
        BOOLEAN is_flagged
        REAL model_confidence
    }
```

`TRANSACTION_` is named `transaction_` in SQL because `transaction` is a
PostgreSQL keyword. `PREDICTION` is the junction table: its composite primary
key ensures one prediction per transaction in each run.

## Tables

### transaction_

| Column | Type | Notes |
| --- | --- | --- |
| transaction_id | BIGSERIAL PK | auto generated |
| dataset_id | BIGINT FK → dataset | NOT NULL, identifies the source dataset |
| type_code | INT FK → transaction_type | NOT NULL |
| origin_account_id | TEXT FK → account | NOT NULL |
| origin_balance_old | NUMERIC(19, 4) | NOT NULL |
| origin_balance_new | NUMERIC(19, 4) | NOT NULL |
| destination_account_id | TEXT FK → account | NOT NULL |
| destination_balance_old | NUMERIC(19, 4) | NOT NULL |
| destination_balance_new | NUMERIC(19, 4) | NOT NULL |
| amount | NUMERIC(19, 4) | NOT NULL |
| step | INT | NOT NULL, time unit from PaySim (1 step = 1 hour) |
| is_fraud | BOOLEAN | NOT NULL, ground truth from dataset |

### model_artifact

| Column | Type | Notes |
| --- | --- | --- |
| artifact_id | BIGSERIAL PK | auto generated |
| model_type | TEXT | NOT NULL, e.g. balanced_rf |
| model_parameters | JSONB | training settings: hyperparameters, sample size, seed, split, row counts |
| feature_set | TEXT | NOT NULL, name of the feature list used (e.g. CLEAN_FEATURES) |
| model_accuracy | REAL | training/test evaluation metric from `metrics.json` |
| model_precision | REAL | training/test precision for the fraud class |
| model_recall | REAL | training/test recall for the fraud class |
| model_f1 | REAL | training/test F1 for the fraud class |
| model_pr_auc | REAL | training/test average precision |
| artifact_path | TEXT | NOT NULL UNIQUE, model folder relative to `/models` |
| trained_at | TIMESTAMPTZ | NOT NULL, timestamp from `metrics.json` |

One row represents one trained model artifact/version. The backend discovers
artifact directories, reads each `metrics.json`, and registers its metadata.
The ONNX file itself remains in the artifact directory; the backend loads
every registered model at startup.

### dataset

| Column | Type | Notes |
| --- | --- | --- |
| dataset_id | BIGSERIAL PK | auto generated |
| dataset_name | TEXT | NOT NULL; uploads use the original filename |
| source_type | TEXT | NOT NULL; `builtin` or `upload` |
| original_filename | TEXT | nullable for the built-in dataset; required for uploads |
| row_count | BIGINT | NOT NULL, non-negative transaction count |
| created_at | TIMESTAMPTZ | NOT NULL, defaults to insertion time |

The built-in PaySim dataset is seeded by `db/init.sql`. An upload creates a
reusable dataset and its transactions in one database transaction; invalid
uploads do not create visible datasets or retain the raw CSV.

### model_run

| Column | Type | Notes |
| --- | --- | --- |
| run_id | BIGSERIAL PK | auto generated; identifies one batch prediction execution |
| artifact_id | BIGINT FK → model_artifact | NOT NULL, selected trained artifact |
| dataset_id | BIGINT FK → dataset | NOT NULL, transactions selected for this run |
| decision_threshold | REAL | NOT NULL, 0-1; scores at or above it are flagged |
| status | TEXT | NOT NULL; queued, running, completed, or failed |
| created_at | TIMESTAMPTZ | NOT NULL, defaults to insertion time |
| started_at | TIMESTAMPTZ | nullable until batch processing starts |
| completed_at | TIMESTAMPTZ | nullable until batch processing finishes |
| model_accuracy | REAL | nullable batch-run metric, computed against ground truth |
| model_precision | REAL | nullable batch-run precision for the fraud class |
| model_recall | REAL | nullable batch-run recall for the fraud class |
| model_f1 | REAL | nullable batch-run F1 for the fraud class |
| model_pr_auc | REAL | not computed for runs, always NULL |

Training metrics belong to `model_artifact`; metrics computed from a prediction
batch belong to `model_run`. Reusing one artifact for multiple thresholds or
prediction runs is therefore supported.

### transaction_type

| Column | Type | Notes |
| --- | --- | --- |
| type_code | INT PK | assigned manually (0-4) |
| type_name | TEXT | NOT NULL UNIQUE, e.g. CASH_IN, PAYMENT |

### account

| Column | Type | Notes |
| --- | --- | --- |
| account_id | TEXT PK | e.g. C1231006815 (C = Customer, M = Merchant) |

### prediction

| Column | Type | Notes |
| --- | --- | --- |
| transaction_id | BIGINT FK → transaction_ | part of PK |
| run_id | BIGINT FK → model_run | ON DELETE CASCADE, part of PK |
| is_flagged | BOOLEAN | NOT NULL, model's verdict |
| model_confidence | REAL | fraud probability, nullable, CHECK (model_confidence BETWEEN 0 AND 1) |
| Composite PK | (run_id, transaction_id) | naturally unique, one prediction per transaction per run |

## Relationships

- `transaction_type` 1:N `transaction_`: each transaction has one type; a type may have many transactions.
- `account` 1:N `transaction_` **twice**: once as origin (the one who starts the transaction), once as destination (the one who receives it)
- `model_artifact` 1:N `model_run`: a trained artifact can be used by multiple prediction runs.
- `dataset` 1:N `transaction_`: every transaction belongs to one source dataset.
- `dataset` 1:N `model_run`: a dataset can be reused by multiple prediction runs.
- `transaction_` N:M `model_run`, resolved with the junction table `prediction`: a run predicts many transactions, and a transaction can be predicted by many runs.

## PaySim CSV uploads

Uploads require the ordered header
`step,type,amount,nameOrig,oldbalanceOrg,newbalanceOrig,nameDest,oldbalanceDest,newbalanceDest,isFraud,isFlaggedFraud`.
The parser validates each row, requires `isFraud` ground truth, accepts only
the five supported transaction types, positive 32-bit steps, finite
non-negative amounts and balances (plain or E-notation, as PaySim writes large
balances like `1.916920493E7`), nonempty account IDs, and 0/1 fraud flags.
Precision is left to PostgreSQL: `NUMERIC(19,4)` rounds values beyond 4
decimal places, and a value of 10^15 or more fails the insert, which rolls
back the whole import. Rows are streamed in bounded batches and
written atomically with the dataset metadata.

## Normalization

> [!NOTE]
> The schema is in 3NF (also satisfies BCNF and 4NF)

- **1NF:** every column holds one atomic value (no lists; the CSV's flat rows already satisfy this)
- **2NF/3NF:** type names live in `transaction_type`, account ids in `account`, and trained-artifact metadata in `model_artifact`, separating those facts from transaction executions. `prediction` has a composite key, and its non-key columns depend on the whole key.
- **BCNF/4NF:** every determinant is a key, and no table stores two independent multivalued facts.

## Indexes

Transaction indexes are built after the bulk load (decision #1); the
model-run-to-artifact index is created with the model tables.

- `idx_tx_origin` on `transaction_(origin_account_id)`, faster account lookups; 0.1ms vs ~120ms seq scan (see results.md)
- `idx_tx_fraud` on `transaction_(transaction_id) WHERE is_fraud`, partial indexing; only 8,213 rows
- `idx_pred_tx` on `prediction(transaction_id)`, PK starts with `run_id`, so lookups by transaction need their own index
- `idx_model_run_artifact` on `model_run(artifact_id)`, for finding executions that used an artifact.
- `idx_transaction_dataset` on `transaction_(dataset_id, transaction_id)`, so the runner can read one dataset's next page already in ID order; this took a 499,999-row run from 182.8s to 12.7s (decision #30, see results.md)
- `idx_model_run_dataset` on `model_run(dataset_id)`, for dataset-scoped run queries.

**Not Indexed:**

- `type_code`: only 5 values, seq scan is faster.
- `destination_account_id`: no query needs it yet.
- `model_artifact`: expected to remain small; it has its primary-key and unique `artifact_path` indexes.

## Omitted / Derived

- `isFlaggedFraud`: Not stored; uploads validate it as 0/1 and drop it. "Flagged" in this app means the model's verdict, `prediction.is_flagged`, for a chosen run (decision #28).
- `kind`: Not stored. Account kind (C = Customer, M = Merchant) can be derived from `account_id` prefix.
