CREATE TABLE transaction_type (
    type_code               INT PRIMARY KEY,
    type_name               TEXT NOT NULL UNIQUE
);

CREATE TABLE account (
    account_id              TEXT PRIMARY KEY
);

CREATE TABLE dataset (
    dataset_id              BIGSERIAL PRIMARY KEY,
    dataset_name            TEXT NOT NULL,
    source_type             TEXT NOT NULL CHECK (source_type IN ('builtin', 'upload')),
    original_filename       TEXT,
    row_count               BIGINT NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (source_type = 'builtin' AND original_filename IS NULL)
        OR (source_type = 'upload' AND original_filename IS NOT NULL)
    )
);

CREATE UNIQUE INDEX idx_dataset_single_builtin ON dataset(source_type) WHERE source_type = 'builtin';

INSERT INTO dataset (dataset_name, source_type) VALUES ('Built-in PaySim', 'builtin');

CREATE TABLE model_artifact (
    artifact_id             BIGSERIAL PRIMARY KEY,
    model_type              TEXT NOT NULL,
    model_parameters        JSONB,
    feature_set             TEXT NOT NULL,
    model_accuracy          REAL,
    model_precision         REAL,
    model_recall            REAL,
    model_f1                REAL,
    model_pr_auc            REAL,
    artifact_path           TEXT NOT NULL UNIQUE,
    trained_at              TIMESTAMPTZ NOT NULL
);

CREATE TABLE model_run (
    run_id                  BIGSERIAL PRIMARY KEY,
    artifact_id             BIGINT REFERENCES model_artifact(artifact_id) NOT NULL,
    dataset_id              BIGINT REFERENCES dataset(dataset_id) NOT NULL,
    decision_threshold      REAL NOT NULL DEFAULT 0.5 CHECK (decision_threshold BETWEEN 0 AND 1),
    status                  TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at              TIMESTAMPTZ,
    completed_at            TIMESTAMPTZ,
    model_accuracy          REAL,
    model_precision         REAL,
    model_recall            REAL,
    model_f1                REAL,
    model_pr_auc            REAL
);

CREATE INDEX idx_model_run_artifact ON model_run(artifact_id);

CREATE TABLE transaction_ (
    transaction_id          BIGSERIAL PRIMARY KEY,
    dataset_id              BIGINT REFERENCES dataset(dataset_id) NOT NULL,
    type_code               INT REFERENCES transaction_type(type_code) NOT NULL,
    origin_account_id       TEXT REFERENCES account(account_id) NOT NULL,
    origin_balance_old      NUMERIC(19, 4) NOT NULL,
    origin_balance_new      NUMERIC(19, 4) NOT NULL,
    destination_account_id  TEXT REFERENCES account(account_id) NOT NULL,
    destination_balance_old NUMERIC(19, 4) NOT NULL,
    destination_balance_new NUMERIC(19, 4) NOT NULL,
    amount                  NUMERIC(19, 4) NOT NULL,
    step                    INT NOT NULL,
    is_fraud                BOOLEAN NOT NULL
);

CREATE TABLE prediction (
    transaction_id          BIGINT REFERENCES transaction_(transaction_id),
    run_id                  BIGINT REFERENCES model_run(run_id) ON DELETE CASCADE,
    is_flagged              BOOLEAN NOT NULL,
    model_confidence        REAL CHECK (model_confidence BETWEEN 0 AND 1),
    PRIMARY KEY(run_id, transaction_id)
);

CREATE UNLOGGED TABLE staging_table (
    step                    INT,
    type_                   TEXT,
    amount                  NUMERIC(19, 4),
    name_orig               TEXT,
    old_bal_orig            NUMERIC(19, 4),
    new_bal_orig            NUMERIC(19, 4),
    name_dest               TEXT,
    old_bal_dest            NUMERIC(19, 4),
    new_bal_dest            NUMERIC(19, 4),
    is_fraud                SMALLINT,
    is_flagged_fraud        SMALLINT
);

COPY staging_table FROM '/data/raw/PS_log.csv' WITH (
    FORMAT csv,
    DELIMITER ',',
    HEADER true
);

BEGIN;

INSERT INTO transaction_type(type_code, type_name) values(0, 'CASH_IN');
INSERT INTO transaction_type(type_code, type_name) values(1, 'CASH_OUT');
INSERT INTO transaction_type(type_code, type_name) values(2, 'DEBIT');
INSERT INTO transaction_type(type_code, type_name) values(3, 'PAYMENT');
INSERT INTO transaction_type(type_code, type_name) values(4, 'TRANSFER');

INSERT INTO account(account_id)
SELECT name_orig FROM staging_table
UNION
SELECT name_dest FROM staging_table;

INSERT INTO transaction_ (
    type_code,
    dataset_id,
    origin_account_id,
    origin_balance_old,
    origin_balance_new,
    destination_account_id,
    destination_balance_old,
    destination_balance_new,
    amount,
    step,
    is_fraud
)
SELECT
    t.type_code,
    d.dataset_id,
    s.name_orig,
    s.old_bal_orig,
    s.new_bal_orig,
    s.name_dest,
    s.old_bal_dest,
    s.new_bal_dest,
    s.amount,
    s.step,
    (s.is_fraud = 1) AS is_fraud
FROM staging_table s
LEFT JOIN transaction_type t
    ON t.type_name = s.type_
CROSS JOIN dataset AS d
WHERE d.source_type = 'builtin';

UPDATE dataset
SET row_count = (SELECT count(*) FROM transaction_)
WHERE source_type = 'builtin';

CREATE INDEX idx_tx_fraud ON transaction_(transaction_id) WHERE is_fraud;
CREATE INDEX idx_tx_origin ON transaction_(origin_account_id);
CREATE INDEX idx_pred_tx ON prediction(transaction_id);
CREATE INDEX idx_transaction_dataset ON transaction_(dataset_id, transaction_id);
CREATE INDEX idx_model_run_dataset ON model_run(dataset_id);

ANALYZE transaction_;

DROP TABLE staging_table;

COMMIT;
