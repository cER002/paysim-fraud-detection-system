import polars as pl
from lazypredict.Supervised import LazyClassifier
from paysim_ml.data import load_transactions
from paysim_ml.features import build_dataset
from sklearn.compose import ColumnTransformer
from sklearn.model_selection import StratifiedShuffleSplit
from sklearn.preprocessing import OneHotEncoder, StandardScaler

df = load_transactions(sample_percent=2, seed=123)
X_train, X_test, y_train, y_test = build_dataset(df)

X_train_pd, y_train_arr = X_train.with_columns(pl.col("type_name").cast(pl.String)).to_pandas(), y_train.to_numpy().ravel()
X_test_pd, y_test_arr = X_test.with_columns(pl.col("type_name").cast(pl.String)).to_pandas(), y_test.to_numpy().ravel()

transformer = ColumnTransformer(
    transformers=[
        (
            "t1",
            OneHotEncoder(sparse_output=False, handle_unknown="ignore"),
            ["type_name"],
        ),
        (
            "num",
            StandardScaler(),
            ["amount", "origin_balance_old", "destination_balance_old"],
        ),
    ],
    remainder="passthrough",
)

scout_size = min(20_000, len(X_train_pd))
sss = StratifiedShuffleSplit(n_splits=1, train_size=scout_size, random_state=123)
scout_idx, _ = next(sss.split(X_train_pd, y_train_arr))

X_sc_train = transformer.fit_transform(X_train_pd.iloc[scout_idx])
X_sc_test = transformer.transform(X_test_pd)
y_sc_train = y_train_arr[scout_idx]

clf = LazyClassifier(verbose=0, ignore_warnings=True, custom_metric=None)
models, _ = clf.fit(X_sc_train, X_sc_test, y_sc_train, y_test_arr)
print(models.sort_values(by="F1 Score", ascending=False).head(10))
