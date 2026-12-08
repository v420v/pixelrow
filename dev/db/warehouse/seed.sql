-- The second PostgreSQL server: a warehouse, a star of large tables in several schemas.
-- Run against the database postgres. Nothing here is random, so every run leaves the same rows.

SELECT format('DROP DATABASE %I WITH (FORCE)', datname) FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres' \gexec
SELECT format('DROP SCHEMA %I CASCADE', nspname) FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname <> 'information_schema' \gexec
CREATE SCHEMA public;
GRANT USAGE ON SCHEMA public TO PUBLIC;

CREATE DATABASE warehouse;
\connect warehouse

CREATE SCHEMA dim;
CREATE SCHEMA fact;
CREATE SCHEMA staging;
CREATE SCHEMA reports;

CREATE TABLE dim.dates (
    date_key     integer PRIMARY KEY,
    date         date NOT NULL UNIQUE,
    year         smallint NOT NULL,
    quarter      smallint NOT NULL,
    month        smallint NOT NULL,
    month_name   text NOT NULL,
    day_of_week  smallint NOT NULL,
    day_name     text NOT NULL,
    is_weekend   boolean NOT NULL
);
COMMENT ON TABLE dim.dates IS 'One row for each day from 2022 to 2025.';

CREATE TABLE dim.regions (
    region_key integer PRIMARY KEY,
    name       text NOT NULL UNIQUE,
    timezone   text NOT NULL
);

CREATE TABLE dim.stores (
    store_key  integer PRIMARY KEY,
    region_key integer NOT NULL REFERENCES dim.regions (region_key),
    code       varchar(8) NOT NULL UNIQUE,
    name       text NOT NULL,
    city       text NOT NULL,
    opened_on  date NOT NULL,
    closed_on  date,
    floor_area numeric(8, 1),
    location   point
);

CREATE TABLE dim.products (
    product_key integer PRIMARY KEY,
    sku         varchar(16) NOT NULL UNIQUE,
    name        text NOT NULL,
    department  text NOT NULL,
    brand       text,
    unit_cost   numeric(10, 2) NOT NULL,
    list_price  numeric(10, 2) NOT NULL
);

CREATE TABLE dim.promotions (
    promotion_key integer PRIMARY KEY,
    name          text NOT NULL,
    discount      numeric(4, 2) NOT NULL CHECK (discount BETWEEN 0 AND 1),
    starts_on     date NOT NULL,
    ends_on       date NOT NULL
);

CREATE TABLE fact.sales (
    sale_id       bigint PRIMARY KEY,
    date_key      integer NOT NULL REFERENCES dim.dates (date_key),
    store_key     integer NOT NULL REFERENCES dim.stores (store_key),
    product_key   integer NOT NULL REFERENCES dim.products (product_key),
    promotion_key integer REFERENCES dim.promotions (promotion_key),
    units         integer NOT NULL,
    revenue       numeric(12, 2) NOT NULL,
    cost          numeric(12, 2) NOT NULL,
    sold_at       timestamptz NOT NULL
);

CREATE TABLE fact.inventory_snapshots (
    date_key    integer NOT NULL REFERENCES dim.dates (date_key),
    store_key   integer NOT NULL REFERENCES dim.stores (store_key),
    product_key integer NOT NULL REFERENCES dim.products (product_key),
    on_hand     integer NOT NULL,
    on_order    integer NOT NULL DEFAULT 0,
    PRIMARY KEY (date_key, store_key, product_key)
);

CREATE TABLE fact.returns (
    return_id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sale_id     bigint NOT NULL REFERENCES fact.sales (sale_id),
    returned_on date NOT NULL,
    units       integer NOT NULL,
    reason      text
);

-- What arrives before it is cleaned: no key, and a document in each row.
CREATE TABLE staging.raw_events (
    received_at timestamptz NOT NULL,
    source      text NOT NULL,
    payload     jsonb NOT NULL
);

CREATE TABLE staging.load_runs (
    run_id      uuid PRIMARY KEY,
    started_at  timestamptz NOT NULL,
    finished_at timestamptz,
    rows_loaded bigint,
    status      text NOT NULL CHECK (status IN ('running', 'succeeded', 'failed')),
    error       text
);

INSERT INTO dim.dates
SELECT
    to_char(d, 'YYYYMMDD')::integer, d, extract(year FROM d), extract(quarter FROM d), extract(month FROM d),
    trim(to_char(d, 'Month')), extract(isodow FROM d), trim(to_char(d, 'Day')), extract(isodow FROM d) >= 6
FROM generate_series(date '2022-01-01', date '2025-12-31', interval '1 day') AS d;

INSERT INTO dim.regions VALUES
    (1, 'North America', 'America/New_York'),
    (2, 'Europe', 'Europe/Berlin'),
    (3, 'Japan', 'Asia/Tokyo'),
    (4, 'South America', 'America/Sao_Paulo'),
    (5, 'Oceania', 'Australia/Sydney');

INSERT INTO dim.stores
SELECT
    n, 1 + n % 5, 'ST' || lpad(n::text, 4, '0'),
    (ARRAY['Central', 'Harbour', 'Station', 'Riverside', 'Old Town', 'Airport'])[1 + n % 6] || ' Store ' || n,
    (ARRAY['Boston', 'Hamburg', '名古屋', 'Curitiba', 'Brisbane', 'Denver', 'Kraków', '札幌', 'Lima', 'Perth'])[1 + n % 10],
    date '2010-01-01' + n * 97,
    CASE WHEN n % 15 = 0 THEN date '2024-06-30' END,
    CASE WHEN n % 8 = 0 THEN NULL ELSE 120 + (n * 37) % 2400 + 0.5 END,
    point(-180 + (n * 47) % 360, -60 + (n * 29) % 120)
FROM generate_series(1, 60) AS n;

INSERT INTO dim.products
SELECT
    n, 'WH-' || lpad(n::text, 6, '0'),
    (ARRAY['Organic', 'Classic', 'Family', 'Value', 'Select'])[1 + n % 5] || ' ' ||
    (ARRAY['Coffee', 'Olive Oil', 'Rice', 'Detergent', 'Notebook', 'Batteries', 'Shampoo', 'Green Tea'])[1 + (n * 3) % 8] || ' #' || n,
    (ARRAY['Grocery', 'Household', 'Stationery', 'Electronics', 'Personal Care'])[1 + (n * 3) % 5],
    CASE WHEN n % 7 = 0 THEN NULL ELSE (ARRAY['Northwind', 'Apex', 'Umbrella', '富士'])[1 + n % 4] END,
    round((0.80 + (n * 53) % 4000 / 100.0)::numeric, 2),
    round(((0.80 + (n * 53) % 4000 / 100.0) * 1.6)::numeric, 2)
FROM generate_series(1, 400) AS n;

INSERT INTO dim.promotions VALUES
    (1, 'New Year', 0.10, '2023-01-01', '2023-01-15'),
    (2, 'Spring Sale', 0.15, '2023-04-01', '2023-04-14'),
    (3, 'Summer Clearance', 0.30, '2023-07-15', '2023-08-15'),
    (4, 'Black Friday', 0.40, '2023-11-24', '2023-11-27'),
    (5, 'Golden Week', 0.20, '2024-04-29', '2024-05-06'),
    (6, 'Back to School', 0.12, '2024-08-20', '2024-09-10');

INSERT INTO fact.sales
SELECT
    n,
    to_char(date '2023-01-01' + (n / 500)::int, 'YYYYMMDD')::integer,
    1 + (n * 7) % 60,
    1 + (n * 13) % 400,
    CASE WHEN n % 9 = 0 THEN 1 + n % 6 END,
    1 + n % 6,
    round(((1 + n % 6) * (1.28 + (((1 + (n * 13) % 400) * 53) % 4000) / 100.0 * 1.6))::numeric, 2),
    round(((1 + n % 6) * (0.80 + (((1 + (n * 13) % 400) * 53) % 4000) / 100.0))::numeric, 2),
    (date '2023-01-01' + (n / 500)::int)::timestamptz + (n % 500) * interval '100 seconds' + interval '8 hours'
FROM generate_series(1, 400000) AS n;
CREATE INDEX sales_date_key_idx ON fact.sales (date_key);
CREATE INDEX sales_store_product_idx ON fact.sales (store_key, product_key);

INSERT INTO fact.inventory_snapshots
SELECT d.date_key, s, p, (d.date_key + s * 7 + p * 3) % 250, CASE WHEN (s + p) % 10 = 0 THEN 48 ELSE 0 END
FROM dim.dates AS d
CROSS JOIN generate_series(1, 10) AS s
CROSS JOIN generate_series(1, 40) AS p
WHERE d.date BETWEEN '2024-01-01' AND '2024-03-31' AND extract(isodow FROM d.date) = 1;

INSERT INTO fact.returns (sale_id, returned_on, units, reason)
SELECT n * 133, date '2023-01-10' + (n * 133 / 500)::int, 1, (ARRAY['damaged', 'wrong item', NULL, 'changed mind', 'expired'])[1 + n % 5]
FROM generate_series(1, 3000) AS n;

INSERT INTO staging.raw_events
SELECT
    timestamptz '2024-06-01 00:00:00+00' + n * interval '17 seconds',
    (ARRAY['pos', 'web', 'mobile', 'partner-feed'])[1 + n % 4],
    jsonb_build_object(
        'event', (ARRAY['scan', 'checkout', 'refund', 'heartbeat'])[1 + n % 4],
        'store', 'ST' || lpad((1 + n % 60)::text, 4, '0'),
        'items', (SELECT jsonb_agg(jsonb_build_object('sku', 'WH-' || lpad((1 + (n + i) % 400)::text, 6, '0'), 'qty', 1 + i)) FROM generate_series(0, n % 4) AS i),
        'meta', jsonb_build_object('version', 1 + n % 3, 'retry', n % 29 = 0)
    )
FROM generate_series(1, 20000) AS n;

INSERT INTO staging.load_runs
SELECT
    md5('run-' || n)::uuid,
    timestamptz '2024-06-01 02:00:00+00' + n * interval '1 day',
    CASE WHEN n = 60 THEN NULL ELSE timestamptz '2024-06-01 02:00:00+00' + n * interval '1 day' + (3 + n % 20) * interval '1 minute' END,
    CASE WHEN n = 60 OR n % 14 = 0 THEN NULL ELSE 180000 + n * 811 END,
    CASE WHEN n = 60 THEN 'running' WHEN n % 14 = 0 THEN 'failed' ELSE 'succeeded' END,
    CASE WHEN n % 14 = 0 THEN E'ERROR: duplicate key value violates unique constraint "sales_pkey"\nDETAIL: Key (sale_id)=(' || n * 1000 || ') already exists.' END
FROM generate_series(1, 60) AS n;

CREATE VIEW reports.store_performance AS
SELECT st.store_key, st.name AS store, r.name AS region, count(*) AS sales, sum(s.units) AS units, sum(s.revenue) AS revenue, sum(s.revenue - s.cost) AS margin
FROM fact.sales AS s
JOIN dim.stores AS st USING (store_key)
JOIN dim.regions AS r USING (region_key)
GROUP BY st.store_key, r.name;

CREATE MATERIALIZED VIEW reports.monthly_sales AS
SELECT d.year, d.month, p.department, sum(s.units) AS units, sum(s.revenue) AS revenue, sum(s.revenue - s.cost) AS margin
FROM fact.sales AS s
JOIN dim.dates AS d USING (date_key)
JOIN dim.products AS p USING (product_key)
GROUP BY d.year, d.month, p.department;
CREATE UNIQUE INDEX monthly_sales_idx ON reports.monthly_sales (year, month, department);

ANALYZE;
