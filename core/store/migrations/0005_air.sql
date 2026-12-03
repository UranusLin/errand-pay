-- +goose Up
-- Aevum Air merchant service (merchants/aevumair). Several merchant instances
-- (Aevum Air, ShadyFly) share this database, so every row is keyed by the
-- merchant address and an instance only ever touches its own rows.

-- Signed carts handed to buyers. order_key = keccak256(abi.encode(vault, order_id))
-- is known at quote time, so GET /air/orders/{orderKey} can answer "quoted".
CREATE TABLE air_quotes (
    merchant        bytea       NOT NULL CHECK (length(merchant) = 20),
    quote_id        text        NOT NULL CHECK (quote_id ~ '^[0-9a-f]{32}$'),
    order_id        bytea       NOT NULL CHECK (length(order_id) = 32),
    order_key       bytea       NOT NULL CHECK (length(order_key) = 32),
    vault           bytea       NOT NULL CHECK (length(vault) = 20),
    task_id         bytea       NOT NULL CHECK (length(task_id) = 32),
    intent_hash     bytea       NOT NULL CHECK (length(intent_hash) = 32),
    cart            jsonb       NOT NULL,
    item            jsonb       NOT NULL,
    amount          numeric(39, 0) NOT NULL CHECK (amount > 0),
    fulfill_by      bigint      NOT NULL,
    expiry          bigint      NOT NULL,
    merchant_sig    bytea       NOT NULL CHECK (length(merchant_sig) = 65),
    duffel_offer_id text        NOT NULL,
    duffel_total    text        NOT NULL,
    duffel_currency text        NOT NULL,
    passenger_ids   jsonb       NOT NULL,
    status          text        NOT NULL DEFAULT 'quoted' CHECK (status IN ('quoted', 'ordered')),
    expires_at      timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant, quote_id),
    UNIQUE (merchant, order_id)
);
CREATE INDEX air_quotes_vault_idx ON air_quotes (merchant, vault, expires_at);
CREATE INDEX air_quotes_order_key_idx ON air_quotes (merchant, order_key);

-- One row per Escrow OrderCreated log naming this merchant. Anyone can create
-- an escrow order for any merchant, so quote_id is nullable and not unique: a
-- log matching no quote (or mismatching it) is recorded and refunded.
CREATE TABLE air_orders (
    merchant          bytea       NOT NULL CHECK (length(merchant) = 20),
    order_key         bytea       NOT NULL CHECK (length(order_key) = 32),
    order_id          bytea       NOT NULL CHECK (length(order_id) = 32),
    quote_id          text,
    buyer             bytea       NOT NULL CHECK (length(buyer) = 20),
    amount            numeric(39, 0) NOT NULL,
    fulfill_by        bigint      NOT NULL,
    block_number      bigint      NOT NULL,
    log_tx            bytea       NOT NULL CHECK (length(log_tx) = 32),
    log_index         integer     NOT NULL,
    status            text        NOT NULL CHECK (status IN (
                          'funded', 'booking', 'booked', 'fulfilled', 'released',
                          'cancelling', 'cancelled', 'stuck')),
    -- Booking guard: CreateOrder may run only while create_calls = 0 or
    -- lookup_clear (a conclusive not-found or a definite Duffel rejection since
    -- the last call). Both are updated in the same statement that authorises a call.
    create_calls      integer     NOT NULL DEFAULT 0,
    lookup_clear      boolean     NOT NULL DEFAULT false,
    last_create_at    timestamptz,
    mode              text        NOT NULL DEFAULT 'instant' CHECK (mode IN ('instant', 'hold')),
    -- Duffel offer the next/last CreateOrder uses; after a re-search it is the
    -- fresh equivalent offer, so when booked it is the offer actually booked.
    offer_id          text,
    -- One re-search per order after offer_request_already_booked / expiry.
    rebook            text        NOT NULL DEFAULT '' CHECK (rebook IN ('', 'pending', 'done')),
    -- Passenger ids of offer_id when it differs from the quoted offer.
    passenger_ids     jsonb,
    -- Set after a create failure that is clean only if no order of ours exists
    -- (airline_error): the next lookup decides; conclusive not-found ->
    -- cancelling with this reason.
    verify_cancel     text        NOT NULL DEFAULT '',
    hold              boolean     NOT NULL DEFAULT false,
    duffel_order_id   text,
    booking_reference text,
    -- Outcome of cancelling a booking we will not be paid for; the follow-up
    -- sweep retries cancel_failed until cancelled or the 24 h window ends (manual).
    duffel_cancel     text        NOT NULL DEFAULT '' CHECK (duffel_cancel IN ('', 'cancelled', 'cancel_failed', 'manual')),
    -- unresolved: the cancel path ends in 'stuck' instead of 'cancelled'
    -- (a Duffel order may exist that the buyer did not pay for).
    unresolved        boolean     NOT NULL DEFAULT false,
    -- failure: a code from merchants/aevumair/failures.go (never raw upstream text).
    failure           text        NOT NULL DEFAULT '' CHECK (failure IN ('',
                          'no_quote', 'quote_mismatch', 'too_late_to_book', 'booking_failed', 'offer_unavailable',
                          'price_changed', 'unknown_outcome_refunded', 'unknown_outcome_needs_manual_check',
                          'deadline_missed', 'unpaid_booking_cancelled', 'unpaid_booking_cancel_pending',
                          'unpaid_booking_needs_manual_cancel', 'escrow_refunded', 'dispute_refunded',
                          'escrow_unexpected', 'refund_failed',
                          'reconciling', 'rate_limited', 'rebooking', 'checking_order', 'chain_lagging')),
    -- Unexpected escrow status seen (and at which block): acted on only when
    -- seen again at a higher block (a lagging node can answer stale state).
    odd_status        text        NOT NULL DEFAULT '',
    odd_block         bigint      NOT NULL DEFAULT 0,
    -- Cancel the Duffel booking only after the escrow is seen Refunded.
    duffel_cancel_pending boolean NOT NULL DEFAULT false,
    -- Follow-up sweep (24 h from followup_since): an unknown Duffel outcome
    -- after give-up, or a booking whose cancel failed. Service clock only.
    followup_since    timestamptz,
    followup_attempts integer     NOT NULL DEFAULT 0,
    followup_next_at  timestamptz,
    followup_done     boolean     NOT NULL DEFAULT false,
    attempts          integer     NOT NULL DEFAULT 0,
    -- Always set from the service clock (never the database's now()).
    next_attempt_at   timestamptz NOT NULL,
    booking_since     timestamptz,
    fulfil_tx         bytea       CHECK (fulfil_tx IS NULL OR length(fulfil_tx) = 32),
    fulfilled_at      bigint,
    release_tx        bytea       CHECK (release_tx IS NULL OR length(release_tx) = 32),
    cancel_tx         bytea       CHECK (cancel_tx IS NULL OR length(cancel_tx) = 32),
    -- The escrow was refunded by someone else (deadline refund, arbiter),
    -- not by our Escrow.cancel.
    escrow_refunded   boolean     NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant, order_key),
    -- No markFulfilled without a stored booking reference.
    CONSTRAINT air_orders_booked_has_reference CHECK (
        status NOT IN ('booked', 'fulfilled', 'released')
        OR (booking_reference IS NOT NULL AND booking_reference <> '' AND duffel_order_id IS NOT NULL)),
    CONSTRAINT air_orders_fulfilled_has_time CHECK (
        status NOT IN ('fulfilled', 'released') OR fulfilled_at IS NOT NULL)
);
CREATE INDEX air_orders_work_idx ON air_orders (merchant, status, next_attempt_at);
CREATE INDEX air_orders_sweep_idx ON air_orders (merchant, followup_next_at) WHERE followup_since IS NOT NULL AND NOT followup_done;

-- Log-polling cursor: the last block whose OrderCreated logs were stored.
CREATE TABLE air_cursor (
    merchant   bytea       PRIMARY KEY CHECK (length(merchant) = 20),
    last_block bigint      NOT NULL CHECK (last_block >= -1),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE air_cursor;
DROP TABLE air_orders;
DROP TABLE air_quotes;
