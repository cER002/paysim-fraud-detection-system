import polars as pl

from .config import db_uri

schema_overrides = {
    "amount": pl.Float64,
    "origin_balance_old": pl.Float64,
    "origin_balance_new": pl.Float64,
    "destination_balance_old": pl.Float64,
    "destination_balance_new": pl.Float64,
    "type_name": pl.Categorical,
}

def build_tx_query(sample_percent: float | None = None, seed: int | None = None) -> str:
    query = ["""
        SELECT
            tx.step,
            tt.type_name,
            tx.amount,
            tx.origin_balance_old,
            tx.origin_balance_new,
            tx.destination_balance_old,
            tx.destination_balance_new,
            tx.is_fraud
        FROM transaction_ tx"""
        ]

    if sample_percent is not None:
        if not (0 <= sample_percent <= 100):
            raise ValueError("sample_percent must be between 0 and 100")

        query.append(f"""
            TABLESAMPLE BERNOULLI({sample_percent}) """)

        if seed is not None:
            query.append(f"REPEATABLE({seed})")

    query.append("""
        JOIN transaction_type tt
        ON tx.type_code = tt.type_code""")

    return "".join(query)


def load_transactions(sample_percent: float | None = None, seed: int | None = None ) -> pl.DataFrame:
    uri = db_uri()
    query = build_tx_query(sample_percent=sample_percent, seed=seed)

    df = pl.read_database_uri(
        query=query, uri=uri, engine="connectorx", schema_overrides=schema_overrides
    )

    return df
print(load_transactions(5.0, 35)["step"].max())
