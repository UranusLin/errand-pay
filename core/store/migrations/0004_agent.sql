-- +goose Up
-- Agent tasks: one row per delegated task. The session key (a throwaway ECDSA
-- key the on-chain vault accepts only within the task's budget) is stored
-- AES-256-GCM encrypted and must be NULL once the task is terminal.
CREATE TABLE agent_tasks (
    id              uuid        PRIMARY KEY,
    owner           bytea       NOT NULL CHECK (length(owner) = 20),
    vault           bytea       NOT NULL CHECK (length(vault) = 20),
    task_id         bytea       UNIQUE CHECK (task_id IS NULL OR length(task_id) = 32),
    prompt          text        NOT NULL,
    constraints     jsonb       NOT NULL DEFAULT '{}',
    intent          jsonb,
    intent_hash     bytea       CHECK (intent_hash IS NULL OR length(intent_hash) = 32),
    session_address bytea       CHECK (session_address IS NULL OR length(session_address) = 20),
    session_key_enc bytea,
    status          text        NOT NULL DEFAULT 'draft' CHECK (status IN (
                        'draft', 'awaiting_signature', 'running', 'waiting_approval',
                        'succeeded', 'failed', 'cancelled', 'expired')),
    result          jsonb,
    failure         text        NOT NULL DEFAULT '',
    expires_at      timestamptz,
    run_started_at  timestamptz,
    run_ended_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    -- A terminal task never keeps its session key.
    CONSTRAINT agent_tasks_terminal_no_key CHECK (
        status NOT IN ('succeeded', 'failed', 'cancelled', 'expired') OR session_key_enc IS NULL)
);
CREATE INDEX agent_tasks_owner_created_idx ON agent_tasks (owner, created_at DESC);
CREATE INDEX agent_tasks_run_started_idx ON agent_tasks (run_started_at) WHERE run_started_at IS NOT NULL;

-- Timeline of what the agent did; seq is gapless per task.
CREATE TABLE agent_steps (
    task       uuid        NOT NULL REFERENCES agent_tasks (id) ON DELETE CASCADE,
    seq        integer     NOT NULL CHECK (seq >= 1),
    kind       text        NOT NULL CHECK (kind IN ('status', 'thought', 'tool_call', 'tool_result', 'payment', 'error')),
    payload    jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task, seq)
);

-- Signed quotes received from merchants during a task.
CREATE TABLE agent_quotes (
    task         uuid        NOT NULL REFERENCES agent_tasks (id) ON DELETE CASCADE,
    quote_id     text        NOT NULL,
    merchant     bytea       NOT NULL CHECK (length(merchant) = 20),
    base_url     text        NOT NULL,
    cart         jsonb       NOT NULL,
    merchant_sig bytea       NOT NULL,
    item         jsonb       NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task, quote_id)
);

-- +goose Down
DROP TABLE agent_quotes;
DROP TABLE agent_steps;
DROP TABLE agent_tasks;
