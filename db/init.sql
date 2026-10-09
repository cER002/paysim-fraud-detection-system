CREATE TABLE transactions (
    id SERIAL PRIMARY KEY,
    step INT,
    type VARCHAR(32),
    amount NUMERIC(15, 2),
    name_orig VARCHAR(16),
    old_balance_org NUMERIC(15, 2),
    new_balance_orig NUMERIC(15, 2),
    name_dest VARCHAR(16),
    old_balance_dest NUMERIC(15, 2),
    new_balance_dest NUMERIC(15, 2),
    is_fraud BOOLEAN,
    is_flagged_fraud BOOLEAN
);

CREATE TABLE fraud_predictions (
    id SERIAL PRIMARY KEY,
    transaction_id INT REFERENCES transactions(id),
    is_flagged BOOLEAN,
    fraud_probability FLOAT,
    predicted_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

COPY transactions (step, type, amount, name_orig, old_balance_org, new_balance_orig, name_dest, old_balance_dest, new_balance_dest, is_fraud, is_flagged_fraud)
FROM '/data/raw/PS_log.csv'
WITH (
    FORMAT csv,
    HEADER true,
    DELIMITER ',',
    NULL '',
    ENCODING 'UTF8'
);

CREATE INDEX idx_transactions_is_fraud ON transactions(is_fraud);
CREATE INDEX idx_fraud_predictions_transaction_id ON fraud_predictions(transaction_id);
CREATE INDEX idx_transactions_type ON transactions(type);
CREATE INDEX idx_transactions_name_orig ON transactions(name_orig);
