# Results

Environment:

- PostgreSQL 18.6 (postgres:18-alpine), Docker compose
- CPU: 12th Gen Intel(R) Core(TM) i7-12700H, 31 GB RAM
- Storage: KIOXIA Exceria Plus G3 NVMe SSD (ext4)
- Host OS: Artix Linux, Kernel 7.2.15
- Config: Postgres defaults
- Dataset: [Synthetic Financial Datasets For Fraud Detection](https://www.kaggle.com/datasets/ealaxi/paysim1)
- Date: 2026-11-16
- Note: Mostly single runs on a laptop, not averaged; does not qualify as a formal benchmark

## Indexed lookup (origin_account_id)

```sql
EXPLAIN ANALYZE SELECT * FROM transaction_ WHERE origin_account_id = 'C1231006815';
```

Output:

```text
                                                           QUERY PLAN                                                           
--------------------------------------------------------------------------------------------------------------------------------
 Index Scan using idx_tx_origin on transaction_  (cost=0.43..8.45 rows=1 width=69) (actual time=0.035..0.037 rows=1.00 loops=1)
   Index Cond: (origin_account_id = 'C1231006815'::text)
   Index Searches: 1
   Buffers: shared hit=4
 Planning Time: 0.060 ms
 Execution Time: 0.104 ms
(6 rows)

Time: 0.570 ms
```

## Unindexed lookup (destination_account_id)

```sql
EXPLAIN ANALYZE SELECT * FROM transaction_ WHERE destination_account_id = 'M1979787155';
```

Output:

```text
                                                           QUERY PLAN                                                            
---------------------------------------------------------------------------------------------------------------------------------
 Gather  (cost=1000.00..118229.79 rows=11 width=69) (actual time=2.054..120.225 rows=1.00 loops=1)
   Workers Planned: 2
   Workers Launched: 2
   Buffers: shared hit=16017 read=68069
   ->  Parallel Seq Scan on transaction_  (cost=0.00..117228.69 rows=5 width=69) (actual time=66.433..104.070 rows=0.33 loops=3)
         Filter: (destination_account_id = 'M1979787155'::text)
         Rows Removed by Filter: 2120873
         Buffers: shared hit=16017 read=68069
 Planning Time: 0.045 ms
 JIT:
   Functions: 6
   Options: Inlining false, Optimization false, Expressions true, Deforming true
   Timing: Generation 0.997 ms (Deform 0.252 ms), Inlining 0.000 ms, Optimization 1.666 ms, Emission 7.239 ms, Total 9.902 ms
 Execution Time: 120.410 ms
(14 rows)

Time: 120.667 ms
```

**Observation:** Without indexes, Postgres scanned all 6.3M rows in parallel (~120ms) with `idx_tx_origin` the same kind of lookup was usually under ~0.1ms, roughly 1,000x faster and ~84,000 buffers vs 4.

## Table Size

```sql
SELECT pg_size_pretty(pg_relation_size('transaction_'));
```

Output: 657MB

## Index Sizes

```sql
SELECT indexrelname, pg_size_pretty(pg_relation_size(indexrelid)) FROM pg_stat_user_indexes;
```

```text
          indexrelname          | pg_size_pretty 
--------------------------------+----------------
 transaction_type_pkey          | 16 kB
 transaction_type_type_name_key | 16 kB
 account_pkey                   | 354 MB
 model_run_pkey                 | 8192 bytes
 transaction__pkey              | 136 MB
 prediction_pkey                | 8192 bytes
 idx_tx_fraud                   | 200 kB
 idx_tx_origin                  | 191 MB
 idx_pred_tx                    | 8192 bytes
(9 rows)

Time: 3.774 ms
```

**Observation:** `idx_tx_origin` takes 191MB, about 29% of the 657MB table, so each index trades disk space for read speed. A partial index on fraud rows `idx_tx_fraud` takes only 200kB because just 0.13% of the rows qualify.

## Sampling and split (2% sample, seed 123)

| Part | Steps | Rows | Fraud Cases | Fraud rate |
| --- | --- | --- | --- | --- |
| Train | 1-355 | 102,311 | 73 | 0.07% |
| Test | 356-743 | 25,287 | 91 | 0.36% |

**Observation:** Normal traffic is front-loaded while fraud is spread across all steps, so the test part has about 5x the fraud rate of train. Precision on test is therefore optimistic. 2% sample results are a rough ranking only. Final metrics come from the full data.

## Model exploration (2% sample, seed 123, time split at step 355)

LazyPredict was trained on 20,000 stratified training rows and tested on the 25,287 test rows (91 fraud).

| Model | Accuracy | Balanced acc. | ROC AUC | F1 (weighted) |
| --- | --- | --- | --- | --- |
| ExtraTrees | 0.9976 | 0.670 | 0.817 | 0.9970 |
| DecisionTree | 0.9973 | 0.698 | 0.698 | 0.9969 |
| Bagging | 0.9975 | 0.648 | 0.714 | 0.9968 |
| RandomForest | 0.9974 | 0.643 | 0.761 | 0.9967 |
| LogisticRegression | 0.9968 | 0.555 | 0.945 | 0.9955 |

**Observation:** every model scores about 99.7% on accuracy and weighted F1, so these columns can't tell the models apart. Only 0.13% of transactions are fraud, so a model that never flags fraud would also score 99.7%. Fraud-class precision, recall and PR-AUC are used instead.

## Final comparison (5% sample, seed 123, time split at step 355)

Train: 255,747 rows. Test: 62,514 rows (about 214 fraud, worked out from the recall values). Threshold 0.5. Precision, recall, F1 and PR-AUC are for the fraud class.

| Model | Accuracy | Precision | Recall | F1 | PR-AUC | File size | Training time |
| --- | --- | --- | --- | --- | --- | --- | --- |
| balanced_rf | 0.9985 | 0.941 | 0.593 | 0.728 | 0.773 | ~2.8MiB | ~4.77469s |
| extra_trees | 0.9983 | 0.973 | 0.509 | 0.669 | 0.759 | ~12Mib | ~4.24551s |

**Observation:** balanced_rf has the better F1 and PR-AUC, so it is the main model. Its precision of 0.94 means about 94 of every 100 flagged transactions are real fraud. Its recall of 0.59 means it finds about 6 of every 10 real frauds. ExtraTrees is more careful (precision 0.97) but misses more (recall 0.51).

**Caveats:** the test part holds about 214 fraud rows, so a gap of a few points between the two models is partly noise. The test fraud rate (about 0.36%) is higher than in the full data (0.13%), so precision here is optimistic. Final numbers should come from the full data.

## Stress test baseline (2026-12-13)

Measured on a freshly initialized database, before any tuning. Same laptop as above.

- Docker: rootless, production Compose files, `max_wal_size=4GB`, otherwise Postgres defaults
- Built-in dataset: 6,362,620 rows, 8,213 fraud
- Runs: balanced_rf, threshold 0.5, batch size 1,000, one run at a time
- Single measurements, not averaged. CPU and memory use were not recorded.

### Load, import and prediction

| Operation | Rows | Time | Rows per second |
| --- | --- | --- | --- |
| Initial load with indexes (until container healthy) | 6,362,620 | 423 s | ~15,000 |
| CSV upload request, 7 MB | 100,000 | 6.9 s | ~14,400 |
| CSV upload request, 37 MB | 499,999 | 37.2 s | ~13,400 |
| Prediction run, uploaded dataset | 100,000 | 10.1 s | ~9,900 |
| Prediction run, uploaded dataset | 499,999 | 182.8 s | ~2,700 |
| Prediction run, built-in dataset | 6,362,620 | 159.3 s | ~40,000 |

After the three runs the database was 2,720 MB, of which `prediction` (with indexes) was 815 MB.

### Read queries

Built-in dataset, `EXPLAIN (ANALYZE, BUFFERS)` after one warm-up execution, measured before the uploads.

| Query | Time | Plan |
| --- | --- | --- |
| Transactions page, first 20 rows | 0.06 ms | primary key index scan |
| Transactions page, `OFFSET 6000000` | 3,232 ms | primary key index scan, reads 6,000,020 rows |
| Count all transactions | 393 ms | parallel sequential scan |
| Count `TRANSFER` transactions | 247 ms | parallel sequential scan |
| Count fraud transactions | 4.4 ms | partial index `idx_tx_fraud` |
| Runner page of 1,000, from the start | 0.80 ms | primary key index scan |
| Runner page of 1,000, after ID 6,000,000 | 0.82 ms | primary key index scan |

**Observation:** keyset pagination (`transaction_id > $1`) costs the same at any depth, while `OFFSET` reads and discards every earlier row.

### Why the 500,000-row run is slower than the full run

The runner reads uploaded and built-in datasets with the same query, but Postgres chose different plans.

| Runner page of 1,000 | Time | Plan |
| --- | --- | --- |
| Built-in, after ID 3,000,000 | 1.0 ms | walks the primary key, stops after 1,000 rows |
| 499,999-row upload, first page | 631 ms | `idx_transaction_dataset`, reads all 499,999 rows, sorts, keeps 1,000 |
| 499,999-row upload, middle page | 366 ms | same plan |

**Observation:** the planner estimated 1 row for the uploaded dataset instead of 499,999. Its statistics were last refreshed before the uploads: 599,999 new rows stay below the default autoanalyze trigger of about 10% of the table. Every page therefore re-reads the dataset, so run time grows roughly with the square of its size.

### Fix: composite index

`idx_transaction_dataset` was rebuilt on `(dataset_id, transaction_id)` instead of `(dataset_id)`. The same 499,999-row file was uploaded again and run with the same settings. Statistics had not been refreshed in between, so the planner had the same stale estimate.

| Measure | Before | After |
| --- | --- | --- |
| Prediction run, 499,999-row upload | 182.8 s | 12.7 s (about 14x faster) |
| Runner page of 1,000, first page | 631 ms | 1.1 ms |
| Runner page of 1,000, middle page | 366 ms | 1.2 ms |
| CSV upload request, 499,999 rows | 37.2 s | 38.3 s |
| Index size | 42 MB (6.4M rows) | 225 MB (7.5M rows) |

**Observation:** the index now matches both the filter and the sort order, so each page reads only its own 1,000 rows. The cost is a larger index. The single upload measurement shows no clear change in import time. Run metrics were identical before and after.

### Run metrics

| Run | Rows | Precision | Recall | F1 |
| --- | --- | --- | --- | --- |
| Uploaded, first 100,000 rows of PaySim | 100,000 | 0.603 | 0.353 | 0.446 |
| Uploaded, first 499,999 rows of PaySim | 499,999 | 0.465 | 0.429 | 0.446 |
| Built-in | 6,362,620 | 0.832 | 0.564 | 0.672 |

**Caveats:** the built-in run includes the rows sampled for training, so it is not a held-out test. The two uploads are the start of the file, inside the training period, and are not representative samples.
