import json
import time
from datetime import UTC, datetime
from pathlib import Path

import numpy as np
import onnxruntime as ort
import polars as pl
from skl2onnx import to_onnx
from sklearn.compose import ColumnTransformer
from sklearn.ensemble import ExtraTreesClassifier, RandomForestClassifier
from sklearn.metrics import (
    accuracy_score,
    average_precision_score,
    f1_score,
    precision_score,
    recall_score,
)
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import OneHotEncoder

from paysim_ml.data import load_transactions
from paysim_ml.features import build_dataset

BASE_DIR = Path(__file__).resolve().parent
MODELS_ROOT = (BASE_DIR / ".." / ".." / "models").resolve()
NUM_COLS = ["amount", "origin_balance_old", "destination_balance_old"]


def preprocessor():
    return ColumnTransformer(
        transformers=[
            (
                "type_encoder",
                OneHotEncoder(
                    categories=[
                        ["CASH_IN", "CASH_OUT", "DEBIT", "PAYMENT", "TRANSFER"]
                    ],
                    handle_unknown="ignore",
                    sparse_output=False,
                ),
                ["type_name"],
            ),
        ],
        remainder="passthrough",
    )


def run_training(sample_percent: float = 20, seed: int = 123):
    print("[DATABASE: LOAD] loading samples from database...")
    df = load_transactions(sample_percent=sample_percent, seed=seed)
    print("[DATABASE: LOAD] Finished")
    X_train, X_test, y_train, y_test = build_dataset(df)

    X_train_pd = X_train.with_columns(pl.col("type_name").cast(pl.String)).to_pandas()
    y_train_arr = y_train.to_numpy()
    X_test_pd = X_test.with_columns(pl.col("type_name").cast(pl.String)).to_pandas()
    y_test_arr = y_test.to_numpy()

    candidates = {
        "balanced_rf": Pipeline(
            steps=[
                ("prep", preprocessor()),
                (
                    "model",
                    RandomForestClassifier(
                        n_estimators=150,
                        class_weight="balanced",
                        random_state=123,
                        n_jobs=-1,
                    ),
                ),
            ]
        ),
        "extra_trees": Pipeline(
            steps=[
                ("prep", preprocessor()),
                (
                    "model",
                    ExtraTreesClassifier(
                        n_estimators=150,
                        class_weight="balanced",
                        random_state=123,
                        n_jobs=-1,
                    ),
                ),
            ]
        ),
    }

    sample_df = X_test_pd.iloc[:100].copy()
    for col in NUM_COLS:
        if col in sample_df.columns:
            sample_df[col] = sample_df[col].astype(np.float32)

    sample_df["type_name"] = sample_df["type_name"].astype(str)

    i = 1
    for name, pipeline in candidates.items():
        print(f"[PIPELINE: FIT] {name}: fitting start... ({i}/{len(candidates)})")

        start = time.perf_counter()

        pipeline.fit(X_train_pd, y_train_arr)

        fitting_finish = time.perf_counter()

        print(f"[PIPELINE: FIT] {name}: fitting complete in {round(fitting_finish - start, 5)} seconds ({i}/{len(candidates)})")

        print(f"[PIPELINE: EVAL] {name}")

        y_pred = pipeline.predict(X_test_pd)
        y_proba = pipeline.predict_proba(X_test_pd)[:, 1]

        run_name = f"{datetime.now(UTC):%Y-%m-%d}_{name}_clean"
        model_dir = MODELS_ROOT / run_name
        model_dir.mkdir(parents=True, exist_ok=True)

        model_metrics = {
            "model_type": name,
            "feature_set": "CLEAN_FEATURES",
            "decision_threshold": 0.5,
            "model_accuracy": float(accuracy_score(y_test_arr, y_pred)),
            "model_precision": float(
                precision_score(y_test_arr, y_pred, pos_label=1, zero_division=0)
            ),
            "model_recall": float(
                recall_score(y_test_arr, y_pred, pos_label=1, zero_division=0)
            ),
            "model_f1": float(
                f1_score(y_test_arr, y_pred, pos_label=1, zero_division=0)
            ),
            "model_pr_auc": float(average_precision_score(y_test_arr, y_proba)),
            "artifact_path": run_name,
            "trained_at": datetime.now(UTC).isoformat(),
            "model_parameters": {
                "sample_percent": sample_percent,
                "seed": seed,
                "train_rows": len(X_train_pd),
                "test_rows": len(X_test_pd),
            },
        }

        metrics_path = model_dir / "metrics.json"
        metrics_path.write_text(json.dumps(model_metrics, indent=2))

        print(f"[PIPELINE: EVAL] wrote to {metrics_path}")

        print(f"[PIPELINE: ONNX] {name}: Converting to ONNX...")

        onnx_model = to_onnx(
            pipeline,
            sample_df,
            target_opset=15,
            options={id(pipeline.named_steps["model"]): {"zipmap": False}},
        )

        onnx_path = model_dir / "model.onnx"
        onnx_path.write_bytes(onnx_model.SerializeToString()) # type: ignore

        print(f"[PIPELINE: ONNX] {name}: saved at {onnx_path}")

        sess = ort.InferenceSession(str(onnx_path), providers=["CPUExecutionProvider"])
        feed = {}

        for inp in sess.get_inputs():
            col_data = sample_df[inp.name].to_numpy()
            if "int" in inp.type:
                feed[inp.name] = col_data.astype(np.int64).reshape(-1, 1)
            elif "float" in inp.type:
                feed[inp.name] = col_data.astype(np.float32).reshape(-1, 1)
            else:
                feed[inp.name] = col_data.astype(str).reshape(-1, 1)

        ort_pred = sess.run(None, feed)[0].ravel() # type: ignore
        sklearn_pred = pipeline.predict(sample_df)
        matches = bool(np.array_equal(ort_pred, sklearn_pred))

        print(f"[PIPELINE: CHECK] parity = {matches}")

        i += 1

    print("[PIPELINE] Finished")


if __name__ == "__main__":
    run_training()
