# Database

## ER Diagram

![Crow's feet diagram of the database schema](diagrams/crows_feet_diagram.png)

## Tables

### transaction_

| Column | Type | Notes |
| --- | --- | --- |
| transction_id | BIGSERIAL PK | auto generated |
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

### model_run

| Column | Type | Notes |
| --- | --- | --- |
| run_id | BIGSERIAL PK | auto generated |
| model_type | TEXT | NOT NULL, e.g. random_forest |
| model_parameters | JSONB | settings of the run: hyperparameters, sample size, seed, split, test counts, feature list |
| feature_set | TEXT | NOT NULL, name of the feature list used (e.g. CLEAN_FEATURES) |
| decision_threshold | REAL | NOT NULL, default 0.5, flag as fraud at or above this probability |
| model_accuracy | REAL | nullable until evaluated |
| model_precision | REAL | nullable until evaluated, fraud class |
| model_recall | REAL | nullable until evaluated, fraud class |
| model_f1 | REAL | nullable until evaluated, fraud class |
| model_pr_auc | REAL | nullable until evaluated |
| artifact_path | TEXT | UNIQUE, folder of the model files, relative to `models/` |
| trained_at | TIMESTAMPTZ | NOT NULL, set from the training script, not by the database |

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
| model_confidence | REAL | nullable, CHECK (model_confidence BETWEEN 0 AND 1) |
| Composite PK | (run_id, transaction_id) | naturally unique, one prediction per transaction per run |

## Relationships

- `transaction_type` 1:N `transaction_`: each transaction has one type; a type may have many transactions.
- `account` 1:N `transaction_` **twice**: once as origin (the one who starts the transaction), once as destination (the recioient ID of teh transaction)
- `transaction_` N:M `model_run`, resolved with the junction tabkle `prediction`: a run predicts many transactions, and a transaction can be predicted by many runs.

## Normalization

> [!NOTE]
> The schema is in 3NF (also satisfies BCNF and 4NF)

- **1NF:** every column holds one atomic value (no lists; the CSV's flat rows already satisfy this)
- **2NF/3NF:** type names line in `transaction_type` and account ids in `account`, so no non-key columns only depends on another non-key column. `prediction` has a composite key, and both of its non-key columns depend on the whole key.
- **BCNF/4NF:** every determinant is a key, and no table stores two independent multivalued facts.
- **Delibarate exception:** `model_type` is repeated as text in `model_run` (see decision #2).

## Indexes

> [!NOTE]
> Built after the bulk load (decision #1)

- `idx_tx_origin` on `transaction_(origin_account_id)`, faster account lookups; 0.1ms vs ~120ms seq scan (see results.md)
- `idx_tx_fraud` on `transaction_(transaction_id) WHERE is_fraud`, partial indexing; only 8,213 rows
- `idx_pred_tx` on `prediction(transaction_id)`, PK starts with `run_id`, so lookups by transaction need their own index

**Not Indexed:**

- `type_code`: only 5 values, seq scan is faster.
- `destination_account_id`: no query needs it yet.
- `model_run`: not large enough to consider indexing.

## Ommited / Derived

- `is_flagged_fraud`: Not stored despite being in the CSV. It is derived with `amount` > 200,000 and can be computed easily.
- `kind`: Not stored. Account kind (C = Customer, M = Merchant) can be derived from `account_id` prefix.
