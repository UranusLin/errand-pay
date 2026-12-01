-- FROZEN after first deployment — add new migrations instead.
-- +goose Up
CREATE TABLE relay_txs (
    id              uuid        PRIMARY KEY,
    kind            text        NOT NULL,
    vault           bytea       NOT NULL CHECK (length(vault) = 20),
    to_addr         bytea       NOT NULL CHECK (length(to_addr) = 20),
    data            bytea       NOT NULL,
    nonce           bigint,
    -- Relayer account that signed at nonce (relayer_state.address at signing).
    sender          bytea       CHECK (sender IS NULL OR length(sender) = 20),
    tx_hash         bytea       CHECK (tx_hash IS NULL OR length(tx_hash) = 32),
    status          text        NOT NULL CHECK (status IN ('queued', 'sent', 'mined', 'failed', 'dropped')),
    error_name      text        NOT NULL DEFAULT '',
    error_detail    text        NOT NULL DEFAULT '',
    gas_used        bigint,
    block_number    bigint,
    idempotency_key text        UNIQUE,
    -- sha256 over (kind, vault, to, data): detects key reuse with another payload.
    payload_hash    bytea       NOT NULL CHECK (length(payload_hash) = 32),
    -- Relayer bookkeeping: the signed transaction currently in flight, every
    -- hash broadcast for this nonce (replacements), and resend accounting.
    raw_tx          bytea,
    hashes          bytea[]     NOT NULL DEFAULT '{}',
    resends         integer     NOT NULL DEFAULT 0,
    -- Index into hashes where cancel transactions (0-value self-transfer at the
    -- same nonce) start; NULL while no cancel has been sent.
    cancel_start    integer,
    sent_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- A nonce is unique per relayer account (a rotated key restarts its own
-- sequence); NULLS NOT DISTINCT keeps rows signed before any binding unique too.
CREATE UNIQUE INDEX relay_txs_sender_nonce_idx ON relay_txs (sender, nonce) NULLS NOT DISTINCT WHERE nonce IS NOT NULL;
CREATE INDEX relay_txs_status_created_idx ON relay_txs (status, created_at);
-- Daily sponsored-gas caps count rows by creation time.
CREATE INDEX relay_txs_created_idx ON relay_txs (created_at);
-- At most one in-flight row per payload: the same signed call submitted under
-- several idempotency keys must not be broadcast (and pay gas) more than once.
CREATE UNIQUE INDEX relay_txs_inflight_payload_idx ON relay_txs (payload_hash) WHERE status IN ('queued', 'sent');

CREATE TABLE relayer_state (
    id         integer PRIMARY KEY CHECK (id = 1),
    next_nonce bigint  NOT NULL CHECK (next_nonce >= 0),
    -- The relayer account next_nonce belongs to; NULL until the first start.
    address    bytea   CHECK (address IS NULL OR length(address) = 20)
);

INSERT INTO relayer_state (id, next_nonce) VALUES (1, 0);

-- +goose Down
DROP TABLE relayer_state;
DROP TABLE relay_txs;
