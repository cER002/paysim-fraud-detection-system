BEGIN;

CREATE TABLE dataset (
    dataset_id          BIGSERIAL PRIMARY KEY,
    dataset_name        TEXT NOT NULL,
    source_type         TEXT NOT NULL CHECK (source_type IN ('builtin', 'upload')),
    original_filename  TEXT,
    row_count           BIGINT NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (source_type = 'builtin' AND original_filename IS NULL)
        OR (source_type = 'upload' AND original_filename IS NOT NULL)
    )
);

CREATE UNIQUE INDEX idx_dataset_single_builtin
    ON dataset(source_type)
    WHERE source_type = 'builtin';

INSERT INTO dataset (dataset_name, source_type, row_count)
SELECT 'Built-in PaySim', 'builtin', count(*)
FROM transaction_;

ALTER TABLE transaction_ ADD COLUMN dataset_id BIGINT;
UPDATE transaction_
SET dataset_id = (SELECT dataset_id FROM dataset WHERE source_type = 'builtin');
ALTER TABLE transaction_ ALTER COLUMN dataset_id SET NOT NULL;
ALTER TABLE transaction_
    ADD CONSTRAINT fk_transaction_dataset
    FOREIGN KEY (dataset_id) REFERENCES dataset(dataset_id);

ALTER TABLE model_run ADD COLUMN dataset_id BIGINT;
UPDATE model_run
SET dataset_id = (SELECT dataset_id FROM dataset WHERE source_type = 'builtin');
ALTER TABLE model_run ALTER COLUMN dataset_id SET NOT NULL;
ALTER TABLE model_run
    ADD CONSTRAINT fk_model_run_dataset
    FOREIGN KEY (dataset_id) REFERENCES dataset(dataset_id);

CREATE INDEX idx_transaction_dataset ON transaction_(dataset_id);
CREATE INDEX idx_model_run_dataset ON model_run(dataset_id);

COMMIT;
