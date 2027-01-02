-- The first PostgreSQL server: a shop, with one of everything the app has to show.
-- Run against the database postgres. Nothing here is random, so every run leaves the same rows.

SELECT format('DROP DATABASE %I WITH (FORCE)', datname) FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres' \gexec
-- The database postgres cannot be dropped while connected to it, so what was put in it is.
SELECT format('DROP SCHEMA %I CASCADE', nspname) FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname <> 'information_schema' \gexec
CREATE SCHEMA public;
GRANT USAGE ON SCHEMA public TO PUBLIC;

CREATE DATABASE shop;
\connect shop

-- ---------------------------------------------------------------------------------------------------------------------
-- public: customers, products and orders
-- ---------------------------------------------------------------------------------------------------------------------

CREATE TYPE product_status AS ENUM ('draft', 'active', 'out_of_stock', 'discontinued');
CREATE TYPE order_status AS ENUM ('pending', 'paid', 'shipped', 'delivered', 'cancelled', 'refunded');
CREATE TYPE payment_method AS ENUM ('card', 'bank_transfer', 'paypal', 'gift_card');

CREATE TABLE customers (
    id             integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email          text NOT NULL UNIQUE,
    name           text NOT NULL,
    country        char(2) NOT NULL,
    is_active      boolean NOT NULL DEFAULT true,
    loyalty_points integer NOT NULL DEFAULT 0 CHECK (loyalty_points >= 0),
    birthday       date,
    notes          text,
    created_at     timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE customers IS 'People who have an account. Some names are not ASCII on purpose.';
COMMENT ON COLUMN customers.notes IS 'Free text from support. NULL for most.';

CREATE TABLE addresses (
    id          integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id integer NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    label       text NOT NULL DEFAULT 'home',
    line1       text NOT NULL,
    line2       text,
    city        text NOT NULL,
    postal_code varchar(12) NOT NULL,
    country     char(2) NOT NULL,
    is_default  boolean NOT NULL DEFAULT false
);
CREATE INDEX addresses_customer_id_idx ON addresses (customer_id);

CREATE TABLE categories (
    id        integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id integer REFERENCES categories (id),
    name      text NOT NULL,
    slug      text NOT NULL UNIQUE
);

CREATE TABLE products (
    id              integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku             varchar(16) NOT NULL UNIQUE,
    name            text NOT NULL,
    category_id     integer NOT NULL REFERENCES categories (id),
    status          product_status NOT NULL DEFAULT 'draft',
    price           numeric(10, 2) NOT NULL CHECK (price >= 0),
    weight_grams    integer,
    tags            text[] NOT NULL DEFAULT '{}',
    attributes      jsonb NOT NULL DEFAULT '{}',
    description     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    discontinued_at timestamptz
);
CREATE INDEX products_category_id_idx ON products (category_id);
CREATE INDEX products_tags_idx ON products USING gin (tags);
CREATE INDEX products_active_price_idx ON products (price) WHERE status = 'active';

CREATE TABLE orders (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id integer NOT NULL REFERENCES customers (id),
    address_id  integer REFERENCES addresses (id) ON DELETE SET NULL,
    status      order_status NOT NULL DEFAULT 'pending',
    currency    char(3) NOT NULL DEFAULT 'USD',
    ordered_at  timestamptz NOT NULL,
    shipped_at  timestamptz,
    note        text
);
CREATE INDEX orders_customer_id_ordered_at_idx ON orders (customer_id, ordered_at DESC);

-- A key of two columns, and a column the database works out.
CREATE TABLE order_items (
    order_id   bigint NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    line_no    smallint NOT NULL,
    product_id integer NOT NULL REFERENCES products (id),
    quantity   integer NOT NULL CHECK (quantity > 0),
    unit_price numeric(10, 2) NOT NULL,
    line_total numeric(12, 2) GENERATED ALWAYS AS (quantity * unit_price) STORED,
    PRIMARY KEY (order_id, line_no)
);
CREATE INDEX order_items_product_id_idx ON order_items (product_id);

CREATE TABLE payments (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    method   payment_method NOT NULL,
    amount   numeric(12, 2) NOT NULL,
    paid_at  timestamptz NOT NULL,
    reference uuid NOT NULL UNIQUE
);

CREATE TABLE shipments (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id     bigint NOT NULL REFERENCES orders (id),
    carrier      text NOT NULL,
    tracking_no  text NOT NULL UNIQUE,
    dispatched_at timestamptz NOT NULL,
    delivered_at timestamptz
);

-- A foreign key of two columns, to the key of two columns above.
CREATE TABLE shipment_items (
    shipment_id bigint NOT NULL REFERENCES shipments (id) ON DELETE CASCADE,
    order_id    bigint NOT NULL,
    line_no     smallint NOT NULL,
    quantity    integer NOT NULL,
    PRIMARY KEY (shipment_id, order_id, line_no),
    FOREIGN KEY (order_id, line_no) REFERENCES order_items (order_id, line_no)
);

CREATE TABLE reviews (
    id          integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  integer NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    customer_id integer NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    rating      smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    title       text,
    body        text,
    created_at  timestamptz NOT NULL,
    UNIQUE (product_id, customer_id)
);

-- Many to many.
CREATE TABLE wishlists (
    customer_id integer NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    product_id  integer NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    added_at    timestamptz NOT NULL,
    PRIMARY KEY (customer_id, product_id)
);

INSERT INTO customers (email, name, country, is_active, loyalty_points, birthday, notes, created_at)
SELECT
    'customer' || n || '@example.' || (ARRAY['com', 'org', 'net', 'jp', 'de'])[1 + n % 5],
    (ARRAY['Alice', 'Bob', 'Carol', 'Dmitri', 'Élodie', 'Farid', 'Grace', 'Hiroshi', 'Ingrid', 'João', '美咲', '太郎', 'Zoë', 'Søren', 'Ngozi', 'Wei'])[1 + n % 16]
        || ' ' ||
    (ARRAY['Anderson', 'Brown', 'Chen', 'Dubois', 'Evans', 'Fischer', 'García', 'Hansen', 'Ito', 'Jovanović', '佐藤', '鈴木', 'O''Brien'])[1 + (n * 7) % 13],
    (ARRAY['US', 'JP', 'DE', 'FR', 'BR', 'GB', 'NG', 'CN', 'SE', 'CA'])[1 + (n * 3) % 10],
    n % 11 <> 0,
    (n * 37) % 5000,
    CASE WHEN n % 6 = 0 THEN NULL ELSE date '1960-01-01' + ((n * 53) % 16000) END,
    CASE
        WHEN n % 25 = 0 THEN 'Asked for invoices by post.'
        WHEN n % 40 = 0 THEN E'Prefers to be called in the morning.\nSecond line of the note.'
        WHEN n % 97 = 0 THEN ''
    END,
    timestamptz '2022-01-01 08:00:00+00' + n * interval '31 hours'
FROM generate_series(1, 500) AS n;

INSERT INTO addresses (customer_id, label, line1, line2, city, postal_code, country, is_default)
SELECT
    1 + (n - 1) % 500,
    CASE WHEN n <= 500 THEN 'home' ELSE 'work' END,
    (100 + (n * 13) % 900) || ' ' || (ARRAY['Maple', 'Oak', 'Cedar', 'Elm', 'Sakura', 'Linden'])[1 + n % 6] || ' Street',
    CASE WHEN n % 4 = 0 THEN 'Apt ' || (1 + n % 40) END,
    (ARRAY['Springfield', 'Osaka', 'München', 'Lyon', 'São Paulo', 'Leeds', 'Lagos', 'Shenzhen', 'Malmö', 'Halifax'])[1 + n % 10],
    lpad(((n * 7919) % 100000)::text, 5, '0'),
    (ARRAY['US', 'JP', 'DE', 'FR', 'BR', 'GB', 'NG', 'CN', 'SE', 'CA'])[1 + n % 10],
    n <= 500
FROM generate_series(1, 700) AS n;

INSERT INTO categories (parent_id, name, slug) VALUES
    (NULL, 'Electronics', 'electronics'),
    (NULL, 'Home & Kitchen', 'home-kitchen'),
    (NULL, 'Books', 'books'),
    (NULL, 'Outdoors', 'outdoors'),
    (1, 'Audio', 'electronics-audio'),
    (1, 'Computers', 'electronics-computers'),
    (1, 'Cameras', 'electronics-cameras'),
    (2, 'Cookware', 'home-cookware'),
    (2, 'Furniture', 'home-furniture'),
    (3, 'Fiction', 'books-fiction'),
    (3, 'Non-fiction', 'books-non-fiction'),
    (4, 'Camping', 'outdoors-camping'),
    (4, 'Cycling', 'outdoors-cycling'),
    (5, 'Headphones', 'electronics-audio-headphones'),
    (5, 'Speakers', 'electronics-audio-speakers'),
    (6, 'Keyboards', 'electronics-computers-keyboards');

INSERT INTO products (sku, name, category_id, status, price, weight_grams, tags, attributes, description, created_at, discontinued_at)
SELECT
    'SKU-' || lpad(n::text, 5, '0'),
    (ARRAY['Compact', 'Classic', 'Premium', 'Everyday', 'Travel', 'Studio', 'Mini', 'Pro'])[1 + n % 8] || ' ' ||
    (ARRAY['Headphones', 'Speaker', 'Keyboard', 'Camera', 'Skillet', 'Armchair', 'Novel', 'Field Guide', 'Tent', 'Bike Light'])[1 + (n * 3) % 10] || ' ' || n,
    (ARRAY[14, 15, 16, 7, 8, 9, 10, 11, 12, 13])[1 + (n * 3) % 10],
    (ARRAY['active', 'active', 'active', 'out_of_stock', 'draft', 'discontinued'])[1 + n % 6]::product_status,
    round((4.99 + (n * 137) % 49900 / 100.0)::numeric, 2),
    CASE WHEN n % 9 = 0 THEN NULL ELSE 50 + (n * 91) % 9000 END,
    CASE n % 4
        WHEN 0 THEN ARRAY['new', 'featured']
        WHEN 1 THEN ARRAY['sale']
        WHEN 2 THEN ARRAY['gift', 'eco', 'bestseller']
        ELSE '{}'::text[]
    END,
    jsonb_build_object(
        'color', (ARRAY['black', 'white', 'red', 'navy', 'olive'])[1 + n % 5],
        'warranty_months', 12 * (1 + n % 3),
        'dimensions', jsonb_build_object('w', 10 + n % 50, 'h', 5 + n % 30, 'd', 2 + n % 20),
        'gift_wrap', n % 2 = 0
    ),
    CASE WHEN n % 5 = 0 THEN NULL ELSE repeat('A dependable choice that does one thing well. ', 1 + n % 6) END,
    timestamptz '2021-06-01 00:00:00+00' + n * interval '4 days 3 hours',
    CASE WHEN n % 6 = 5 THEN timestamptz '2024-03-01 00:00:00+00' + n * interval '1 day' END
FROM generate_series(1, 200) AS n;

INSERT INTO orders (customer_id, address_id, status, currency, ordered_at, shipped_at, note)
SELECT
    1 + (n * 17) % 500,
    CASE WHEN n % 13 = 0 THEN NULL ELSE 1 + (n * 17) % 500 END,
    (ARRAY['delivered', 'delivered', 'delivered', 'shipped', 'paid', 'pending', 'cancelled', 'refunded'])[1 + n % 8]::order_status,
    (ARRAY['USD', 'USD', 'EUR', 'JPY', 'GBP'])[1 + n % 5],
    timestamptz '2023-01-01 00:00:00+00' + n * interval '3 hours 31 minutes',
    CASE WHEN n % 8 IN (0, 1, 2, 3) THEN timestamptz '2023-01-02 09:00:00+00' + n * interval '3 hours 31 minutes' END,
    CASE WHEN n % 50 = 0 THEN 'Leave with the neighbour if nobody is in.' END
FROM generate_series(1, 5000) AS n;

INSERT INTO order_items (order_id, line_no, product_id, quantity, unit_price)
SELECT o.id, l, p.id, 1 + (o.id + l) % 4, p.price
FROM orders AS o
CROSS JOIN LATERAL generate_series(1, 1 + (o.id % 5)::int) AS l
JOIN products AS p ON p.id = 1 + (o.id * 31 + l * 7) % 200;

INSERT INTO payments (order_id, method, amount, paid_at, reference)
SELECT
    o.id,
    (ARRAY['card', 'card', 'paypal', 'bank_transfer', 'gift_card'])[1 + o.id % 5]::payment_method,
    (SELECT sum(line_total) FROM order_items WHERE order_id = o.id),
    o.ordered_at + interval '4 minutes',
    md5('payment-' || o.id)::uuid
FROM orders AS o
WHERE o.status NOT IN ('pending', 'cancelled');

INSERT INTO shipments (order_id, carrier, tracking_no, dispatched_at, delivered_at)
SELECT
    o.id,
    (ARRAY['DHL', 'UPS', 'Yamato', 'La Poste'])[1 + o.id % 4],
    'TRK' || lpad(o.id::text, 10, '0'),
    o.shipped_at,
    CASE WHEN o.status = 'delivered' THEN o.shipped_at + interval '2 days 5 hours' END
FROM orders AS o
WHERE o.shipped_at IS NOT NULL;

INSERT INTO shipment_items (shipment_id, order_id, line_no, quantity)
SELECT s.id, i.order_id, i.line_no, i.quantity
FROM shipments AS s
JOIN order_items AS i ON i.order_id = s.order_id;

INSERT INTO reviews (product_id, customer_id, rating, title, body, created_at)
SELECT
    1 + n % 200,
    1 + n % 499,
    1 + (n * 7) % 5,
    CASE WHEN n % 3 = 0 THEN NULL ELSE (ARRAY['Great', 'Fine', 'Not for me', 'Would buy again', '最高でした', 'Très bien'])[1 + n % 6] END,
    CASE WHEN n % 7 = 0 THEN NULL ELSE repeat('It arrived on time and works as described. ', 1 + n % 12) END,
    timestamptz '2023-02-01 12:00:00+00' + n * interval '9 hours'
FROM generate_series(1, 1200) AS n;

INSERT INTO wishlists (customer_id, product_id, added_at)
SELECT 1 + n % 500, 1 + n % 199, timestamptz '2024-01-01 00:00:00+00' + n * interval '47 minutes'
FROM generate_series(1, 800) AS n;

CREATE VIEW order_totals AS
SELECT o.id AS order_id, o.customer_id, o.status, o.ordered_at, count(i.*) AS lines, coalesce(sum(i.line_total), 0) AS total
FROM orders AS o
LEFT JOIN order_items AS i ON i.order_id = o.id
GROUP BY o.id;

CREATE VIEW active_products AS
SELECT p.id, p.sku, p.name, c.name AS category, p.price
FROM products AS p
JOIN categories AS c ON c.id = p.category_id
WHERE p.status = 'active';

CREATE MATERIALIZED VIEW product_sales AS
SELECT p.id AS product_id, p.name, sum(i.quantity) AS units, sum(i.line_total) AS revenue
FROM products AS p
JOIN order_items AS i ON i.product_id = p.id
GROUP BY p.id;
CREATE UNIQUE INDEX product_sales_product_id_idx ON product_sales (product_id);

-- ---------------------------------------------------------------------------------------------------------------------
-- showcase: one table for each thing that is awkward to show
-- ---------------------------------------------------------------------------------------------------------------------

CREATE SCHEMA showcase;

CREATE TYPE showcase.mood AS ENUM ('sad', 'ok', 'happy');
CREATE TYPE showcase.point3d AS (x double precision, y double precision, z double precision);
CREATE DOMAIN showcase.percentage AS numeric(5, 2) CHECK (VALUE BETWEEN 0 AND 100);

-- Sequences: one that has given values, one that has given none, one whose name needs quoting, and the one a serial column owns.
CREATE SEQUENCE showcase.invoice_numbers START WITH 1000 INCREMENT BY 10;
SELECT setval('showcase.invoice_numbers', 1250);
CREATE SEQUENCE showcase.unused_numbers;
CREATE SEQUENCE showcase."Odd Numbers" INCREMENT BY -2 MAXVALUE 99 CYCLE;
CREATE TABLE showcase.serials (id serial PRIMARY KEY, note text);

CREATE TABLE showcase.data_types (
    id              integer PRIMARY KEY,
    label           text NOT NULL,
    a_smallint      smallint,
    a_bigint        bigint,
    a_numeric       numeric(30, 10),
    a_real          real,
    a_double        double precision,
    a_money         money,
    a_percentage    showcase.percentage,
    a_boolean       boolean,
    a_char          char(8),
    a_varchar       varchar(40),
    a_text          text,
    a_bytea         bytea,
    a_date          date,
    a_time          time,
    a_timetz        timetz,
    a_timestamp     timestamp,
    a_timestamptz   timestamptz,
    an_interval     interval,
    a_uuid          uuid,
    a_json          json,
    a_jsonb         jsonb,
    an_xml          xml,
    an_int_array    integer[],
    a_text_array    text[],
    a_2d_array      integer[][],
    an_enum         showcase.mood,
    a_composite     showcase.point3d,
    an_inet         inet,
    a_cidr          cidr,
    a_macaddr       macaddr,
    a_point         point,
    an_int4range    int4range,
    a_tstzrange     tstzrange,
    a_bit           bit(8),
    a_tsvector      tsvector
);

INSERT INTO showcase.data_types VALUES
    (1, 'ordinary values',
        12, 1234567890123, 12345.6789, 3.14, 2.718281828459045, 1234.56, 42.5, true,
        'abc', 'varchar value', 'Some ordinary text.', '\xdeadbeef',
        '2024-02-29', '13:45:10', '13:45:10+09', '2024-02-29 13:45:10', '2024-02-29 13:45:10+09', '1 year 2 months 3 days 04:05:06',
        '0b7e4d3a-6c1f-4e52-9d7b-2f1a8c9e5b40', '{"a": 1, "b": [true, null]}', '{"name": "PixelRow", "tags": ["db", "client"], "nested": {"depth": 2}}', '<note lang="en">hello</note>',
        '{1,2,3}', '{"one","two words","with, comma"}', '{{1,2},{3,4}}', 'happy', '(1.5,2.5,3.5)',
        '192.168.1.10', '10.0.0.0/8', '08:00:2b:01:02:03', '(1.5,-2.5)', '[1,10)', '[2024-01-01 00:00:00+00,2024-02-01 00:00:00+00)',
        B'10101010', to_tsvector('english', 'The quick brown fox jumps over the lazy dog')),
    (2, 'all NULL',
        NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL,
        NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
    (3, 'extremes',
        -32768, 9223372036854775807, 99999999999999999999.9999999999, 'NaN', 'Infinity', -92233720368547758.08, 100, false,
        '', '', '', '\x',
        '0001-01-01', '00:00:00', '23:59:59.999999-12', '4713-01-01 00:00:00 BC', 'infinity', '-178000000 years',
        '00000000-0000-0000-0000-000000000000', 'null', '[]', '<empty/>',
        '{}', '{NULL,""}', '{{NULL,1},{2,NULL}}', 'sad', '(,,)',
        '::1', '2001:db8::/32', 'ff:ff:ff:ff:ff:ff', '(0,0)', 'empty', '(,)',
        B'00000000', ''),
    (4, 'text that is hard to show',
        0, 0, 0, 0, -0.0, 0, 0, true,
        'tab	here', '  padded with spaces  ', E'Line one\nLine two\n\tindented line three\r\nWindows line', '\x00010203ff',
        '2024-12-31', '23:59:59', '00:00:00+00', '2024-12-31 23:59:59.999999', '2024-12-31 23:59:59.999999+00', '00:00:00',
        'ffffffff-ffff-ffff-ffff-ffffffffffff', '"just a string"', '{"emoji": "🐘", "quote": "she said \"hi\"", "日本語": "キー"}', '<a><b>nested</b></a>',
        '{-1,0,1}', '{"quote \" inside","back\\slash","🐘"}', '{{1},{2}}', 'ok', '(0,0,0)',
        '255.255.255.255/32', '0.0.0.0/0', '00:00:00:00:00:00', '(1e300,-1e300)', '[-2147483648,2147483647)', '[2024-01-01 00:00:00+00,)',
        B'11111111', 'a:1A b:2B'),
    (5, 'other scripts',
        1, 1, 1, 1, 1, 1, 1, true,
        '日本語', 'Ελληνικά', 'こんにちは世界 · مرحبا بالعالم · שלום עולם · Привет, мир · 👩‍👩‍👧‍👦 🇯🇵 · ｆｕｌｌｗｉｄｔｈ · e̊ combining', '\xe38182',
        '2024-01-01', '09:00:00', '09:00:00+09', '2024-01-01 09:00:00', '2024-01-01 09:00:00+09', '1 day',
        '123e4567-e89b-12d3-a456-426614174000', '{"挨拶": "こんにちは"}', '{"挨拶": "こんにちは", "rtl": "مرحبا"}', '<挨拶>こんにちは</挨拶>',
        '{1}', '{"日本語","العربية"}', '{{1}}', 'happy', '(1,2,3)',
        '2001:db8::1', '192.168.0.0/16', '01:23:45:67:89:ab', '(35.68,139.69)', '[1,2)', '[2024-01-01 00:00:00+09,2024-01-02 00:00:00+09)',
        B'00001111', to_tsvector('simple', 'こんにちは 世界'));

-- Names that have to be quoted, and a name of a column that is a keyword.
CREATE TABLE showcase."Mixed Case Table" (
    "Id"          integer PRIMARY KEY,
    "select"      text,
    "order"       integer,
    "with space"  text,
    "semi;colon"  text,
    "日本語の列"   text
);
INSERT INTO showcase."Mixed Case Table" VALUES
    (1, 'a keyword as a column', 1, 'space in the name', 'a semicolon in the name', '値'),
    (2, NULL, 2, NULL, NULL, NULL);

CREATE TABLE showcase."user" (
    id     integer PRIMARY KEY,
    "user" text NOT NULL,
    "table" text
);
INSERT INTO showcase."user" VALUES (1, 'root', 'user'), (2, 'guest', NULL);

-- No key: rows of it cannot be told apart, so the app does not offer to edit them.
CREATE TABLE showcase.no_primary_key (
    logged_at timestamptz NOT NULL,
    level     text NOT NULL,
    message   text NOT NULL
);
INSERT INTO showcase.no_primary_key
SELECT timestamptz '2024-05-01 00:00:00+00' + n * interval '13 seconds', (ARRAY['debug', 'info', 'info', 'warn', 'error'])[1 + n % 5], 'Message number ' || n
FROM generate_series(1, 300) AS n;
INSERT INTO showcase.no_primary_key VALUES
    ('2024-05-02 00:00:00+00', 'info', 'This row is here twice.'),
    ('2024-05-02 00:00:00+00', 'info', 'This row is here twice.');

CREATE TABLE showcase.empty_table (
    id         integer PRIMARY KEY,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- More columns than fit in a window.
SELECT 'CREATE TABLE showcase.wide_table (id integer PRIMARY KEY, ' || string_agg(format('col_%s %s', lpad(n::text, 2, '0'), (ARRAY['integer', 'text', 'numeric(8,2)', 'boolean', 'date'])[1 + n % 5]), ', ' ORDER BY n) || ')'
FROM generate_series(1, 80) AS n \gexec
SELECT 'INSERT INTO showcase.wide_table SELECT r, ' || string_agg((ARRAY[
    format('r * %s', n),
    format('''r'' || r || ''c%s''', n),
    format('round(r * %s / 7.0, 2)', n),
    format('(r + %s) %% 2 = 0', n),
    format('date ''2024-01-01'' + r + %s', n)])[1 + n % 5], ', ' ORDER BY n) || ' FROM generate_series(1, 100) AS r'
FROM generate_series(1, 80) AS n \gexec

-- Cells far longer than a column is wide.
CREATE TABLE showcase.long_values (
    id      integer PRIMARY KEY,
    title   text NOT NULL,
    body    text NOT NULL,
    payload jsonb NOT NULL
);
INSERT INTO showcase.long_values
SELECT
    n,
    'Document ' || n,
    repeat('Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. ', n * 20)
        || E'\n\n' || repeat(E'A paragraph on a line of its own.\n', n * 5),
    (SELECT jsonb_agg(jsonb_build_object('index', i, 'name', 'item ' || i, 'values', jsonb_build_array(i, i * 2, i * 3))) FROM generate_series(1, n * 30) AS i)
FROM generate_series(1, 20) AS n;

-- Enough rows that they are read a page at a time.
CREATE TABLE showcase.many_rows (
    id         bigint PRIMARY KEY,
    bucket     integer NOT NULL,
    label      text NOT NULL,
    amount     numeric(12, 2) NOT NULL,
    created_at timestamptz NOT NULL
);
INSERT INTO showcase.many_rows
SELECT n, n % 1000, 'row ' || n, round((n * 7919 % 1000000) / 100.0, 2), timestamptz '2020-01-01 00:00:00+00' + n * interval '1 minute'
FROM generate_series(1, 250000) AS n;
CREATE INDEX many_rows_bucket_idx ON showcase.many_rows (bucket);

-- ---------------------------------------------------------------------------------------------------------------------
-- audit: a partitioned table
-- ---------------------------------------------------------------------------------------------------------------------

CREATE SCHEMA audit;

CREATE TABLE audit.events (
    id          bigint GENERATED ALWAYS AS IDENTITY,
    occurred_at timestamptz NOT NULL,
    actor       text NOT NULL,
    action      text NOT NULL,
    target      text,
    details     jsonb NOT NULL DEFAULT '{}',
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);
CREATE TABLE audit.events_2024_q1 PARTITION OF audit.events FOR VALUES FROM ('2024-01-01') TO ('2024-04-01');
CREATE TABLE audit.events_2024_q2 PARTITION OF audit.events FOR VALUES FROM ('2024-04-01') TO ('2024-07-01');
CREATE TABLE audit.events_2024_q3 PARTITION OF audit.events FOR VALUES FROM ('2024-07-01') TO ('2024-10-01');
CREATE TABLE audit.events_default PARTITION OF audit.events DEFAULT;

INSERT INTO audit.events (occurred_at, actor, action, target, details)
SELECT
    timestamptz '2024-01-01 00:00:00+00' + n * interval '53 minutes',
    'customer' || (1 + n % 500) || '@example.com',
    (ARRAY['login', 'logout', 'order.create', 'order.cancel', 'profile.update', 'password.reset'])[1 + n % 6],
    CASE WHEN n % 6 IN (2, 3) THEN 'order:' || (1 + n % 5000) END,
    jsonb_build_object('ip', '203.0.113.' || (n % 255), 'ok', n % 17 <> 0)
FROM generate_series(1, 8000) AS n;

-- Functions and a procedure, with two functions of one name.
CREATE FUNCTION showcase.discounted(price numeric, percent showcase.percentage) RETURNS numeric
LANGUAGE sql IMMUTABLE AS $$ SELECT round(price * (100 - percent) / 100, 2) $$;

CREATE FUNCTION showcase.discounted(price numeric) RETURNS numeric
LANGUAGE sql IMMUTABLE AS $$ SELECT showcase.discounted(price, 10) $$;

CREATE PROCEDURE showcase.forget_events(before timestamptz)
LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM audit.events WHERE occurred_at < before;
END
$$;

-- Triggers: one on a partitioned table, which the server copies to every partition, two of one name on two tables, and one whose name needs quoting.
-- They only tell whoever listens that rows changed, and are made once the rows are in, so they change none.
CREATE FUNCTION showcase.announce() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('changes', TG_TABLE_SCHEMA || '.' || TG_TABLE_NAME || ' ' || TG_OP);
    RETURN NULL;
END
$$;

CREATE TRIGGER events_announce AFTER INSERT ON audit.events
FOR EACH ROW EXECUTE FUNCTION showcase.announce();

CREATE TRIGGER announce AFTER INSERT OR UPDATE OR DELETE ON showcase.serials
FOR EACH STATEMENT EXECUTE FUNCTION showcase.announce();

CREATE TRIGGER announce AFTER INSERT OR UPDATE OR DELETE ON showcase.empty_table
FOR EACH STATEMENT EXECUTE FUNCTION showcase.announce();

CREATE TRIGGER "Announce Mixed Case" AFTER UPDATE OF "select" ON showcase."Mixed Case Table"
FOR EACH ROW WHEN (OLD."select" IS DISTINCT FROM NEW."select") EXECUTE FUNCTION showcase.announce();

ANALYZE;

-- Made after the ANALYZE above, and kept from the autovacuum that would analyze it, so that the server has no estimate of its rows.
CREATE TABLE showcase.never_analyzed (
    id   integer PRIMARY KEY,
    note text NOT NULL
) WITH (autovacuum_enabled = false);
INSERT INTO showcase.never_analyzed
SELECT n, 'note ' || n FROM generate_series(1, 300) AS n;

-- ---------------------------------------------------------------------------------------------------------------------
-- shop_archive: a second database of the server, which a session on shop does not read
-- ---------------------------------------------------------------------------------------------------------------------

-- The orders of the years before those shop keeps. Its orders has the name of the table of shop, other columns and other rows.
CREATE DATABASE shop_archive;
\connect shop_archive

CREATE TABLE customers (
    id    integer PRIMARY KEY,
    email text NOT NULL UNIQUE,
    name  text NOT NULL
);

CREATE TABLE orders (
    id          bigint PRIMARY KEY,
    customer_id integer NOT NULL REFERENCES customers (id),
    status      text NOT NULL,
    total_cents integer NOT NULL CHECK (total_cents >= 0),
    ordered_at  timestamptz NOT NULL,
    archived_on date NOT NULL
);
COMMENT ON TABLE orders IS 'Orders moved out of shop once their year was closed.';

INSERT INTO customers (id, email, name) VALUES
    (9001, 'archived.ada@example.com', 'Archived Ada'),
    (9002, 'archived.bo@example.com', 'Archived Bo'),
    (9003, 'archived.cy@example.com', 'Archived Cy');

INSERT INTO orders (id, customer_id, status, total_cents, ordered_at, archived_on) VALUES
    (900001, 9001, 'delivered', 12900, '2019-03-04 10:15:00+00', '2020-01-15'),
    (900002, 9001, 'refunded',   4500, '2019-06-21 18:40:00+00', '2020-01-15'),
    (900003, 9002, 'delivered', 87000, '2019-11-29 08:05:00+00', '2020-01-15'),
    (900004, 9003, 'cancelled',     0, '2020-02-02 12:00:00+00', '2021-01-15'),
    (900005, 9003, 'delivered',  2350, '2020-08-17 21:30:00+00', '2021-01-15');

CREATE VIEW delivered_orders AS
SELECT o.id, c.name AS customer, o.total_cents, o.ordered_at
FROM orders o JOIN customers c ON c.id = o.customer_id
WHERE o.status = 'delivered';

ANALYZE;
