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

**Observation:** Without indexes, Postgres scanned all 6.3M rows in parallel (~120ms) with `idx_tx_origin` the same kind of lookup were usually under ~0.1ms, roughly 1,000x times faster and ~84,000 buffers vs 4.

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

**Observation:** `idx_tx_origin` takes 191MB, about 29% of the 657MB table, so each index trades disk space of read speed, A partial index on fraud rows `idx_tx_fraud` takes only 200kB because jsut 0.13% of the rows qualify.

## Sampling and split (2% sample, seed 123)

| Part | Steps | Rows | Fraud Cases | Fraud rate |
| --- | --- | --- | --- | --- |
| Train | 1-355 | 102,311 | 73 | 0.07% |
| Test | 356-743 | 25,287 | 91 | 0.36% |

**Observation:** Normal traffic is front-loaded while fraud is spread across all steps, so the test part has about 5x the fraud rate of train. Precision on test is therefore optimistic. 2% sample results are a rough ranking only. Final metrics come from the full data.
