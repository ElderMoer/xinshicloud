ALTER TABLE users
    ADD COLUMN IF NOT EXISTS sms_activation_credits INTEGER NOT NULL DEFAULT 0;

ALTER TABLE redeem_codes
    ALTER COLUMN type TYPE VARCHAR(32);

CREATE TABLE IF NOT EXISTS sms_activations (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    activation_id VARCHAR(64) NOT NULL,
    service VARCHAR(32) NOT NULL,
    country VARCHAR(32),
    phone_number VARCHAR(64) NOT NULL,
    sms_code VARCHAR(64),
    status VARCHAR(32) NOT NULL DEFAULT 'waiting',
    credit_cost INTEGER NOT NULL DEFAULT 1,
    credit_refunded BOOLEAN NOT NULL DEFAULT FALSE,
    raw_response TEXT,
    error_message TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sms_activations_activation_id
    ON sms_activations(activation_id);

CREATE INDEX IF NOT EXISTS idx_sms_activations_user_id_created_at
    ON sms_activations(user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_sms_activations_status_expires_at
    ON sms_activations(status, expires_at);
