-- +goose Up
-- Single-use Sign-In with Ethereum nonces.
CREATE TABLE siwe_nonces (
    nonce      text        PRIMARY KEY,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX siwe_nonces_expires_idx ON siwe_nonces (expires_at);

-- +goose Down
DROP TABLE siwe_nonces;
