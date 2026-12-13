-- The CockroachDB server: the books of a payments company, with what CockroachDB has and PostgreSQL has not.
-- seed.sh drops every database before this runs. Nothing here is random, so every run leaves the same rows.

CREATE DATABASE ledger;
USE ledger;

CREATE TYPE account_kind AS ENUM ('checking', 'savings', 'merchant', 'treasury');
CREATE TYPE transfer_status AS ENUM ('pending', 'posted', 'failed', 'reversed');

CREATE TABLE currencies (
    code     CHAR(3) PRIMARY KEY,
    name     STRING NOT NULL,
    decimals INT2 NOT NULL DEFAULT 2,
    symbol   STRING
);

-- Keys are UUIDs, as rows of a cluster are spread by their key and numbers in order would crowd one end.
CREATE TABLE customers (
    id         UUID PRIMARY KEY,
    email      STRING NOT NULL UNIQUE,
    name       STRING NOT NULL,
    country    CHAR(2) NOT NULL,
    region     STRING AS (CASE WHEN country IN ('US', 'CA', 'BR') THEN 'americas' WHEN country IN ('JP', 'SG', 'AU') THEN 'apac' ELSE 'emea' END) STORED,
    tags       STRING[] NOT NULL DEFAULT ARRAY[],
    profile    JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL,
    INDEX customers_region_idx (region, created_at DESC),
    INVERTED INDEX customers_profile_idx (profile)
);
COMMENT ON TABLE customers IS 'People and companies that hold accounts. Some names are not ASCII on purpose.';

CREATE TABLE accounts (
    id          UUID PRIMARY KEY,
    customer_id UUID NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    kind        account_kind NOT NULL,
    currency    CHAR(3) NOT NULL REFERENCES currencies (code),
    balance     DECIMAL(18, 2) NOT NULL DEFAULT 0,
    overdraft   DECIMAL(18, 2) NOT NULL DEFAULT 0,
    opened_on   DATE NOT NULL,
    closed_on   DATE,
    CONSTRAINT accounts_balance_ck CHECK (balance >= -overdraft),
    INDEX accounts_customer_idx (customer_id) STORING (kind, balance),
    -- What the app reads often is kept apart from what it rarely does.
    FAMILY hot (id, balance),
    FAMILY cold (customer_id, kind, currency, overdraft, opened_on, closed_on)
);

CREATE TABLE transfers (
    id           UUID PRIMARY KEY,
    from_account UUID NOT NULL REFERENCES accounts (id),
    to_account   UUID NOT NULL REFERENCES accounts (id),
    amount       DECIMAL(18, 2) NOT NULL CHECK (amount > 0),
    currency     CHAR(3) NOT NULL REFERENCES currencies (code),
    status       transfer_status NOT NULL DEFAULT 'pending',
    reference    STRING,
    metadata     JSONB,
    requested_at TIMESTAMPTZ NOT NULL,
    posted_at    TIMESTAMPTZ,
    -- Spread over buckets, so that rows arriving in the order of time do not all land in one place.
    INDEX transfers_requested_idx (requested_at) USING HASH,
    INDEX transfers_from_idx (from_account, requested_at DESC),
    INDEX transfers_pending_idx (requested_at) WHERE status = 'pending'
);

-- Each transfer is two entries that cancel out, by a key of two columns.
CREATE TABLE entries (
    transfer_id UUID NOT NULL REFERENCES transfers (id) ON DELETE CASCADE,
    line        INT2 NOT NULL,
    account_id  UUID NOT NULL REFERENCES accounts (id),
    amount      DECIMAL(18, 2) NOT NULL,
    PRIMARY KEY (transfer_id, line)
);

CREATE TABLE exchange_rates (
    base   CHAR(3) NOT NULL REFERENCES currencies (code),
    quote  CHAR(3) NOT NULL REFERENCES currencies (code),
    day    DATE NOT NULL,
    rate   DECIMAL(18, 8) NOT NULL,
    PRIMARY KEY (base, quote, day)
);

-- A dispute points at one entry, by a foreign key of two columns.
CREATE TABLE disputes (
    id          UUID PRIMARY KEY,
    transfer_id UUID NOT NULL,
    line        INT2 NOT NULL,
    reason      STRING NOT NULL,
    evidence    BYTES,
    opened_at   TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    FOREIGN KEY (transfer_id, line) REFERENCES entries (transfer_id, line) ON DELETE CASCADE
);

CREATE SEQUENCE statement_numbers START 1000;
-- Two values given, so that the sequence stands somewhere.
SELECT nextval('statement_numbers'), nextval('statement_numbers');

CREATE SCHEMA audit;

-- No key given: CockroachDB makes one, in a column named rowid that SELECT * leaves out.
CREATE TABLE audit.events (
    happened_at TIMESTAMPTZ NOT NULL,
    actor       STRING NOT NULL,
    action      STRING NOT NULL,
    subject     UUID,
    details     JSONB NOT NULL DEFAULT '{}'
);

INSERT INTO currencies VALUES
    ('USD', 'US dollar', 2, '$'), ('EUR', 'Euro', 2, '€'), ('JPY', 'Japanese yen', 0, '¥'),
    ('GBP', 'Pound sterling', 2, '£'), ('BRL', 'Brazilian real', 2, 'R$'), ('KWD', 'Kuwaiti dinar', 3, NULL);

INSERT INTO customers (id, email, name, country, tags, profile, created_at)
SELECT
    md5('customer-' || n::STRING)::UUID,
    'holder' || n::STRING || '@example.' || (ARRAY['com', 'org', 'jp', 'de'])[1 + n % 4],
    (ARRAY['Aisha', 'Bruno', 'Chen', 'Dalia', 'Emeka', 'Freja', 'Gustavo', 'Hana', '美咲', '健太', 'Zoë', 'Łukasz'])[1 + n % 12] || ' ' ||
        (ARRAY['Abdi', 'Bianchi', 'Castro', 'Dubois', 'Eriksen', 'Fofanah', '伊藤', '中村', 'O''Connor'])[1 + (n * 5) % 9],
    (ARRAY['US', 'JP', 'DE', 'BR', 'GB', 'SG', 'CA', 'FR', 'AU', 'NG'])[1 + (n * 3) % 10],
    CASE n % 4 WHEN 0 THEN ARRAY['vip', 'business'] WHEN 1 THEN ARRAY['new'] WHEN 2 THEN ARRAY[]::STRING[] ELSE ARRAY['verified'] END,
    jsonb_build_object(
        'kyc', jsonb_build_object('level', 1 + n % 3, 'checked', n % 7 <> 0),
        'language', (ARRAY['en', 'ja', 'de', 'pt'])[1 + n % 4],
        'devices', n % 5
    ),
    TIMESTAMPTZ '2021-01-01 00:00:00+00' + (n * INTERVAL '7 hours')
FROM generate_series(1, 800) AS n;

INSERT INTO accounts (id, customer_id, kind, currency, balance, overdraft, opened_on, closed_on)
SELECT
    md5('account-' || n::STRING)::UUID,
    md5('customer-' || (1 + (n - 1) % 800)::STRING)::UUID,
    (ARRAY['checking', 'checking', 'savings', 'merchant', 'treasury'])[1 + n % 5]::account_kind,
    (ARRAY['USD', 'USD', 'EUR', 'JPY', 'GBP', 'BRL'])[1 + n % 6],
    round(((n * 7919) % 5000000)::DECIMAL / 100, 2),
    CASE WHEN n % 5 < 2 THEN 500 ELSE 0 END,
    DATE '2021-01-05' + (n % 1200),
    CASE WHEN n % 41 = 0 THEN DATE '2024-09-30' END
FROM generate_series(1, 1400) AS n;

INSERT INTO transfers (id, from_account, to_account, amount, currency, status, reference, metadata, requested_at, posted_at)
SELECT
    md5('transfer-' || n::STRING)::UUID,
    md5('account-' || (1 + (n * 17) % 1400)::STRING)::UUID,
    md5('account-' || (1 + (n * 17 + 1 + n % 1300) % 1400)::STRING)::UUID,
    round((1 + (n * 104729) % 250000)::DECIMAL / 100, 2),
    (ARRAY['USD', 'USD', 'EUR', 'JPY', 'GBP', 'BRL'])[1 + n % 6],
    (ARRAY['posted', 'posted', 'posted', 'posted', 'posted', 'posted', 'pending', 'failed', 'reversed'])[1 + n % 9]::transfer_status,
    CASE WHEN n % 4 = 0 THEN NULL ELSE 'INV-' || lpad(n::STRING, 7, '0') END,
    CASE WHEN n % 3 = 0 THEN NULL ELSE jsonb_build_object('channel', (ARRAY['api', 'app', 'branch'])[1 + n % 3], 'memo', 'Payment ' || n::STRING, 'retries', n % 4) END,
    TIMESTAMPTZ '2023-01-01 00:00:00+00' + (n * INTERVAL '4 minutes 13 seconds'),
    CASE WHEN n % 9 < 6 THEN TIMESTAMPTZ '2023-01-01 00:00:30+00' + (n * INTERVAL '4 minutes 13 seconds') END
FROM generate_series(1, 20000) AS n;

INSERT INTO entries (transfer_id, line, account_id, amount)
SELECT id, 1, from_account, -amount FROM transfers WHERE status IN ('posted', 'reversed')
UNION ALL
SELECT id, 2, to_account, amount FROM transfers WHERE status IN ('posted', 'reversed');

INSERT INTO exchange_rates (base, quote, day, rate)
SELECT 'USD', q.code, DATE '2024-01-01' + d, round((q.rate * (1 + ((d * 37) % 200 - 100)::DECIMAL / 10000))::DECIMAL, 8)
FROM (VALUES ('EUR', 0.92), ('JPY', 148.5), ('GBP', 0.79), ('BRL', 4.95), ('KWD', 0.307)) AS q (code, rate)
CROSS JOIN generate_series(0, 180) AS d;

INSERT INTO disputes (id, transfer_id, line, reason, evidence, opened_at, resolved_at)
SELECT
    md5('dispute-' || n::STRING)::UUID,
    md5('transfer-' || (n * 9)::STRING)::UUID,
    2,
    (ARRAY['Not recognised by the holder', 'Charged twice', 'Goods not received', '金額が違います'])[1 + n % 4],
    CASE WHEN n % 3 = 0 THEN decode('255044462d312e37' || lpad(to_hex(n), 8, '0'), 'hex') END,
    TIMESTAMPTZ '2024-02-01 09:00:00+00' + (n * INTERVAL '5 hours'),
    CASE WHEN n % 4 <> 0 THEN TIMESTAMPTZ '2024-02-04 09:00:00+00' + (n * INTERVAL '5 hours') END
FROM generate_series(1, 300) AS n;

INSERT INTO audit.events (happened_at, actor, action, subject, details)
SELECT
    TIMESTAMPTZ '2024-03-01 00:00:00+00' + (n * INTERVAL '97 seconds'),
    (ARRAY['system', 'ops@pixelrow.example', 'risk@pixelrow.example', 'api'])[1 + n % 4],
    (ARRAY['transfer.post', 'transfer.fail', 'account.open', 'account.close', 'limit.change', 'login'])[1 + n % 6],
    CASE WHEN n % 6 = 5 THEN NULL ELSE md5('transfer-' || n::STRING)::UUID END,
    jsonb_build_object('ip', '203.0.113.' || (n % 255)::STRING, 'ok', n % 19 <> 0)
FROM generate_series(1, 9000) AS n;

CREATE VIEW account_summary AS
SELECT a.id AS account_id, c.name AS holder, a.kind, a.currency, a.balance, count(e.transfer_id) AS entries
FROM accounts AS a
JOIN customers AS c ON c.id = a.customer_id
LEFT JOIN entries AS e ON e.account_id = a.id
GROUP BY a.id, c.name, a.kind, a.currency, a.balance;

CREATE MATERIALIZED VIEW daily_volume AS
SELECT requested_at::DATE AS day, currency, count(*) AS transfers, sum(amount) AS volume
FROM transfers WHERE status = 'posted'
GROUP BY 1, 2;
