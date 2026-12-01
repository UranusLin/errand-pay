-- +goose Up
-- Indexer state and projections. Addresses and hashes are bytea; amounts are
-- numeric(39,0) (uint128 fits in 39 digits).
CREATE TABLE cursor (
    id    integer PRIMARY KEY CHECK (id = 1),
    block bigint  NOT NULL
);

CREATE TABLE events (
    tx_hash    bytea       NOT NULL CHECK (length(tx_hash) = 32),
    log_index  integer     NOT NULL,
    block      bigint      NOT NULL,
    block_time timestamptz NOT NULL,
    address    bytea       NOT NULL CHECK (length(address) = 20),
    vault      bytea       CHECK (vault IS NULL OR length(vault) = 20),
    name       text        NOT NULL,
    payload    jsonb       NOT NULL,
    PRIMARY KEY (tx_hash, log_index)
);

CREATE INDEX events_vault_pos_idx ON events (vault, block, log_index) WHERE vault IS NOT NULL;
CREATE INDEX events_block_idx ON events (block, log_index);

CREATE TABLE vaults (
    address                bytea         PRIMARY KEY CHECK (length(address) = 20),
    owner                  bytea         NOT NULL UNIQUE CHECK (length(owner) = 20),
    daily_limit            numeric(39,0) NOT NULL DEFAULT 0,
    auto_approve_threshold numeric(39,0) NOT NULL DEFAULT 0,
    paused                 boolean       NOT NULL DEFAULT false,
    created_block          bigint        NOT NULL
);

CREATE TABLE payees (
    vault   bytea   NOT NULL REFERENCES vaults (address),
    payee   bytea   NOT NULL CHECK (length(payee) = 20),
    allowed boolean NOT NULL,
    PRIMARY KEY (vault, payee)
);

CREATE TABLE tasks (
    vault       bytea         NOT NULL REFERENCES vaults (address),
    task_id     bytea         NOT NULL CHECK (length(task_id) = 32),
    session_key bytea         NOT NULL CHECK (length(session_key) = 20),
    budget      numeric(39,0) NOT NULL,
    spent       numeric(39,0) NOT NULL DEFAULT 0,
    expiry      bigint        NOT NULL,
    intent_hash bytea         NOT NULL CHECK (length(intent_hash) = 32),
    status      text          NOT NULL CHECK (status IN ('open', 'revoked', 'closed')),
    PRIMARY KEY (vault, task_id)
);

CREATE TABLE approvals (
    vault    bytea         NOT NULL REFERENCES vaults (address),
    id       bigint        NOT NULL,
    task_id  bytea         NOT NULL CHECK (length(task_id) = 32),
    order_id bytea         NOT NULL CHECK (length(order_id) = 32),
    merchant bytea         NOT NULL CHECK (length(merchant) = 20),
    amount   numeric(39,0) NOT NULL,
    -- vault ApprovalStatus: 0 None, 1 Pending, 2 Approved, 3 Rejected, 4 Expired
    status   smallint      NOT NULL,
    PRIMARY KEY (vault, id)
);

CREATE TABLE orders (
    order_key  bytea         PRIMARY KEY CHECK (length(order_key) = 32),
    buyer      bytea         NOT NULL CHECK (length(buyer) = 20),
    merchant   bytea         NOT NULL CHECK (length(merchant) = 20),
    order_id   bytea         NOT NULL CHECK (length(order_id) = 32),
    amount     numeric(39,0) NOT NULL,
    fulfill_by bigint        NOT NULL,
    status     text          NOT NULL CHECK (status IN ('created', 'fulfilled', 'released', 'disputed', 'refunded')),
    proof_hash bytea         CHECK (proof_hash IS NULL OR length(proof_hash) = 32),
    -- Set from the vault's CartPaid event.
    task_id    bytea         CHECK (task_id IS NULL OR length(task_id) = 32)
);

CREATE INDEX orders_buyer_idx ON orders (buyer);

CREATE TABLE channels (
    channel_id          bytea         PRIMARY KEY CHECK (length(channel_id) = 32),
    vault               bytea         CHECK (vault IS NULL OR length(vault) = 20),
    task_id             bytea         CHECK (task_id IS NULL OR length(task_id) = 32),
    payer               bytea         NOT NULL CHECK (length(payer) = 20),
    payee               bytea         NOT NULL CHECK (length(payee) = 20),
    deposit             numeric(39,0) NOT NULL,
    settled             numeric(39,0) NOT NULL DEFAULT 0,
    close_requested_at  bigint,
    finalized           boolean       NOT NULL DEFAULT false
);

CREATE INDEX channels_vault_idx ON channels (vault) WHERE vault IS NOT NULL;

-- +goose Down
DROP TABLE channels;
DROP TABLE orders;
DROP TABLE approvals;
DROP TABLE tasks;
DROP TABLE payees;
DROP TABLE vaults;
DROP TABLE events;
DROP TABLE cursor;
