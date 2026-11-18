# Decisions

## 1. Server-side COPY with volume mount
Date: 2026-10-09
Status: accepted

**Context:** Need to load 6.3M lines; row-by-row INSERT is too slow
**Decision:** use `COPY ... FROM ... WITH` on server side, mount `./data/raw read-only` into the container at `/data/raw`.
**Consequences:** Very fast bulk loads on first start-ups; the file must exist on server's filesystem.

## 2. No separate table for models
Date: 2026-11-13
Status: accepted

**Context:** ER draft had a MODEL with composite PK (model_id, model_type), which seemed a little too redundant.
**Decision:** Store `model_type` in `MODEL_RUN` table as a TEXT column.
**Consequences:** The type string repeats on every run with same model type (minor redundancy); one fewer table and join. in the case `model_type` needs its own attributes supersede this decision
**Alternatives:** Separate MODEL table

## 3. BIGSERIAL for transaction_id
Date: 2026-11-16
Status: accepted

**Context:** INT caps at 2.1B-ish and the CSV had no id, so the DB needs to generate one.
**Decision:** use BIGSERIAL type.
**Consequences:** 8 bytes per ID; FK columns need to be BIGINT; gaps in the ids are normal.

## 4. Load CSV through a staging table
Date: 2026-11-16
Status: accepted

**Context:** CSV shape (names, 0/1 flags) doesn't match the schema (FK's, BOOLEAN's)
**Decision:** COPY raw into staging, then transform with `INSERT ... SELECT ...`, then drop the table.
**Consequences:** Loading and validation are separate; costs an extra transform and temporary extra disk space

## 5. Make staging UNLOGGED
Date: 2026-11-16
Status: accepted

**Context:** Staging data is disposable and reloadable from CSV.
**Desicion:** keep the staging table unlogged (skips WAL)
**Consequences:** Faster writes to staging, data will be lost on crash which is acceptable.

## 6. shadcn/ui instead of Tremor for the frontend
Date: 2026-11-17
Status: accepted

**Context:** Initially started with Tremor for dashboard components
**Decision:** Switched to shadcn/ui
**Consequences:** shadcn/ui is more active project with active support for React + Vite framework
