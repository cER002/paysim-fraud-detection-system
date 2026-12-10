# Project guidance

## Project goal

This is a PaySim fraud-detection dashboard for the CMP307 database and machine
learning integration project. PostgreSQL stores transactions and prediction
runs; the Go API is intended to fetch transactions, run ONNX inference, and
persist predictions; the React/Vite frontend is intended to browse transactions
and model runs. Python trains models from PostgreSQL and exports ONNX artifacts.

The assignment requires demonstrating both directions of database/model
integration: query data from the database for ML processing and save model
outputs back to the database. The proposal calls for batch prediction runs,
run history, per-transaction confidence, and comparison against ground truth.
Keep database reads and inference bounded in chunks rather than loading the
entire 6.3-million-row dataset into memory.

The schema separates trained ONNX artifacts (`model_artifact`) from individual
batch executions (`model_run`). One artifact may be selected by many runs;
`prediction` rows belong to an execution through `run_id`. Training metrics
and artifact metadata come from each artifact folder's `metrics.json`; metrics
computed from a prediction batch belong to its `model_run`.

## Verified model contract

The clean PaySim models exported by `ml/src/paysim_ml/train.py` have these
inputs (verified using Python ONNX Runtime):

| Name | ONNX type | Shape |
| --- | --- | --- |
| `type_name` | `tensor(string)` | `[None, 1]` |
| `amount` | `tensor(float)` | `[None, 1]` |
| `origin_balance_old` | `tensor(float)` | `[None, 1]` |
| `destination_balance_old` | `tensor(float)` | `[None, 1]` |

Outputs:

| Name | ONNX type | Shape |
| --- | --- | --- |
| `label` | `tensor(int64)` | `[None]` |
| `probabilities` | `tensor(float)` | `[None, 2]` |

`None` is a dynamic batch dimension. For a batch of `N` transactions, input
shapes are `[N, 1]`, labels are `[N]`, and probabilities are `[N, 2]`.
`type_name` is a string input; the exported pipeline contains its one-hot
encoding, so do not duplicate that preprocessing in Go.

The training code uses `zipmap=False`, so probabilities are a dense array.
Confirm the model's class order (for example, from the fitted estimator's
`classes_`) before assuming which probability column represents fraud.
Use the configured decision threshold to derive `is_flagged`; the predicted
label and threshold-based flag are related but distinct outputs.

## ONNX Runtime in Go

- `ONNXRUNTIME_LIB` identifies the native ONNX Runtime shared library
  (`libonnxruntime.so` in the current Linux container). Set it with
  `ort.SetSharedLibraryPath` before initializing the runtime.
- The `.onnx` artifact path is a separate value passed to session creation.
- Initialize the ONNX Runtime environment once during application startup,
  before creating tensors or sessions. Destroy it at shutdown, after models
  and their resources have been closed.
- A model object should own its reusable model session. `AdvancedSession`
  uses the tensors supplied at construction and those tensors must remain
  alive while the session uses them. Destroy sessions before their tensors.
- Choose inference sessions/tensors to support bounded variable-sized batches.
  Do not assume one-row fixed tensors meet the batch-run requirement. If shared
  buffers are used concurrently, synchronize the full update/run/read sequence
  or use isolated buffers.
- Handle constructor failures without leaking resources already allocated.
  Return errors with useful operation context; do not silently ignore cleanup
  or inference failures.

## Repository and documentation

- Review related code and existing documentation before making architectural
  changes. Keep `docs/`, setup instructions, and diagrams consistent with the
  actual Compose files, Dockerfile, and implementation.
- Record meaningful architecture or schema choices in `docs/decisions.md`.
- The root `docs/` folder contains the assignment-oriented architecture,
  database, setup, and results documentation. Keep reported metrics and
  benchmark caveats accurate.
- Trained models under `ml/models/` and the ONNX Runtime library under
  `backend/runtime/` are currently Git-ignored while they may still change.
  The project owner plans to commit selected finalized artifacts later; do not
  commit them without an explicit request. Until then, setup docs should explain
  how to generate or supply these files.
- Never add secrets or real `.env` values to source control.

## Working with the project owner

The owner is learning Go and wants to understand and present the implementation.
When working interactively on Go code, teach in manageable steps, explain the
reason for design choices and errors, and distinguish verified facts from
assumptions. Do not make a code change when the owner asks only for an
explanation; when implementing, still provide a clear explanation of what
changed and why.

The owner prefers to author application code. Unless explicitly asked to edit
implementation files, provide concise, exact code placements instead. Do not
repeat broad explanations or make unsolicited refactors. For frontend guidance,
include imports, complete relevant JSX, and Tailwind classes. Check the
"Current status" section of `CLAUDE.md` for branch status, remaining work, and
confirmed decisions before continuing an ongoing feature.

## Dataset integration

- `GET /api/v1/datasets` lists the built-in dataset and reusable uploaded
  datasets. `POST /api/v1/datasets` accepts multipart field `file`.
- New runs require both `artifact_id` and `dataset_id`; the built-in dataset is
  the frontend default. Upload success does not start a run.
- CSV imports require the supported ordered PaySim header with `isFraud`,
  reject invalid rows as a whole, have a 50 MiB upload cap, and persist parsed
  transactions plus metadata in PostgreSQL (not the uploaded raw file).
- Keep dataset reads/inference chunked, and keep every transaction, prediction,
  and metric scoped to the run's dataset.
- Existing databases use the explicit migration in `db/migrations/`; fresh
  databases use `db/init.sql`. Do not apply the migration after fresh init.

Keep the owner's current uncommitted frontend work intact. Never stage, commit,
merge, or discard changes without explicit approval.
