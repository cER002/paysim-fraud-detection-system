# Project guidance

PaySim fraud-detection dashboard. PostgreSQL holds transactions and runs, a Go
API runs ONNX inference in chunks and saves predictions, React/Vite shows them,
Python trains the models.

## Working in this repository

- Do not assume who the user is: they may be an author, a reviewer or a grader.
- Answer and do what is asked directly. Do not tutor, quiz or hand parts of the
  task back to the user unless they ask for that.
- No unsolicited refactors, and no code changes when asked only to explain.
- Separate verified facts from assumptions.
- Never commit secrets or `.env`.

## Rules the code must keep

- Model inputs, each `[N, 1]`: `type_name` (string), `amount`,
  `origin_balance_old`, `destination_balance_old` (float). Outputs: `label`
  int64 `[N]`, `probabilities` float `[N, 2]`. One-hot encoding is inside the
  model. Confirm class order before picking the fraud column.
- `is_flagged` comes from the run's threshold, not from the model's label.
  PaySim's `isFlaggedFraud` is ignored (decision #28).
- ONNX Runtime is initialized once; sessions are destroyed before their tensors,
  and models before the runtime.
- Reads and inference stay chunked; predictions and metrics are scoped to the
  run's dataset.
- Uploads are validated in full, then imported in one transaction (50 MiB cap).
- `model_artifact` is a trained model; `model_run` is one execution of it.
- Record meaningful design changes in `docs/decisions.md`, and keep `docs/`
  matching the code.
