import polars as pl

CLEAN_FEATURES = [
    "type_name",
    "amount",
    "origin_balance_old",
    "destination_balance_old",
]
LEAKY_FEATURES = [
    "type_name",
    "amount",
    "origin_balance_old",
    "origin_balance_new",
    "destination_balance_old",
    "destination_balance_new",
]


def build_dataset(
    df: pl.DataFrame, features: list[str] | None = None, train_percent: float = 0.8
) -> tuple[pl.DataFrame, pl.DataFrame, pl.Series, pl.Series]:

    if features is None:
        features = CLEAN_FEATURES

    split_at = int(df["step"].quantile(quantile=train_percent)) # type: ignore
    df_train = df.filter(pl.col("step") <= split_at)
    df_test = df.filter(pl.col("step") > split_at)

    return (
        df_train.select(features),
        df_test.select(features),
        df_train["is_fraud"],
        df_test["is_fraud"],
    )
