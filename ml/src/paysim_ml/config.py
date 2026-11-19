import os
from urllib.parse import quote_plus


def db_uri() -> str:
    user = os.environ["POSTGRES_USER"]
    password = quote_plus(os.environ["POSTGRES_PASSWORD"])
    db = os.environ["POSTGRES_DB"]
    host = os.getenv("DB_HOST", "localhost")
    port = os.getenv("DB_PORT", "5432")

    return f"postgresql://{user}:{password}@{host}:{port}/{db}"
