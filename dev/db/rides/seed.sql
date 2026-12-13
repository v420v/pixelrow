-- The TiDB server: the trips of a ride service, with what TiDB has and MySQL has not.
-- seed.sh drops every database before this runs. Nothing here is random, so every run leaves the same rows.

SET NAMES utf8mb4;
SET SESSION cte_max_recursion_depth = 100000;
-- An AUTO_RANDOM key takes a value only when asked to, and the ids here are written out so that they stay the same.
SET SESSION allow_auto_random_explicit_insert = TRUE;

CREATE DATABASE rides CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
USE rides;

CREATE TABLE cities (
    id       SMALLINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name     VARCHAR(60) NOT NULL,
    country  CHAR(2) NOT NULL,
    timezone VARCHAR(40) NOT NULL,
    base_fare DECIMAL(6, 2) NOT NULL,
    per_km    DECIMAL(6, 2) NOT NULL,
    UNIQUE KEY cities_name_uq (name)
) COMMENT = 'Where the service runs.';

CREATE TABLE drivers (
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    city_id    SMALLINT UNSIGNED NOT NULL,
    name       VARCHAR(80) NOT NULL,
    email      VARCHAR(120) NOT NULL,
    rating     DECIMAL(3, 2) NULL,
    languages  SET('en', 'ja', 'de', 'fr', 'es') NOT NULL DEFAULT 'en',
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    joined_on  DATE NOT NULL,
    UNIQUE KEY drivers_email_uq (email),
    KEY drivers_city_idx (city_id),
    CONSTRAINT drivers_city_fk FOREIGN KEY (city_id) REFERENCES cities (id)
);

-- The key is not what the rows are stored by: TiDB keeps them by a hidden id, and the key as an index beside them.
CREATE TABLE vehicles (
    plate      VARCHAR(12) NOT NULL,
    driver_id  INT UNSIGNED NOT NULL,
    model      VARCHAR(60) NOT NULL,
    seats      TINYINT UNSIGNED NOT NULL DEFAULT 4,
    features   JSON NOT NULL,
    PRIMARY KEY (plate) NONCLUSTERED,
    -- An index of each value of the array, which finds the vehicles that have one feature.
    KEY vehicles_features_idx ((CAST(features -> '$.tags' AS CHAR(20) ARRAY))),
    CONSTRAINT vehicles_driver_fk FOREIGN KEY (driver_id) REFERENCES drivers (id) ON DELETE CASCADE
);

-- The ids are spread over the whole range of a BIGINT, so that no one node takes every new row.
CREATE TABLE riders (
    id         BIGINT NOT NULL AUTO_RANDOM PRIMARY KEY,
    email      VARCHAR(120) NOT NULL,
    name       VARCHAR(80) NOT NULL,
    home_city  SMALLINT UNSIGNED NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY riders_email_uq (email),
    CONSTRAINT riders_city_fk FOREIGN KEY (home_city) REFERENCES cities (id) ON DELETE SET NULL
);

-- Trip numbers come from a sequence. TiDB lists it among the tables and has no rows to read from it, so the app shows it in a folder of its own.
CREATE SEQUENCE trip_numbers START WITH 700001 INCREMENT BY 1;

CREATE TABLE trips (
    id             BIGINT NOT NULL AUTO_RANDOM PRIMARY KEY,
    number         BIGINT NOT NULL,
    rider_id       BIGINT NOT NULL,
    driver_id      INT UNSIGNED NULL,
    city_id        SMALLINT UNSIGNED NOT NULL,
    status         ENUM('requested', 'accepted', 'riding', 'completed', 'canceled') NOT NULL DEFAULT 'requested',
    requested_at   DATETIME NOT NULL,
    picked_up_at   DATETIME NULL,
    dropped_off_at DATETIME NULL,
    distance_km    DECIMAL(6, 2) NULL,
    fare           DECIMAL(8, 2) NULL,
    minutes        INT AS (TIMESTAMPDIFF(MINUTE, picked_up_at, dropped_off_at)) VIRTUAL,
    note           VARCHAR(200) NULL,
    UNIQUE KEY trips_number_uq (number),
    KEY trips_rider_idx (rider_id, requested_at),
    KEY trips_driver_idx (driver_id),
    CONSTRAINT trips_rider_fk FOREIGN KEY (rider_id) REFERENCES riders (id),
    CONSTRAINT trips_driver_fk FOREIGN KEY (driver_id) REFERENCES drivers (id) ON DELETE SET NULL,
    CONSTRAINT trips_city_fk FOREIGN KEY (city_id) REFERENCES cities (id)
);

CREATE TABLE payments (
    trip_id  BIGINT NOT NULL PRIMARY KEY,
    method   ENUM('card', 'wallet', 'cash') NOT NULL,
    amount   DECIMAL(8, 2) NOT NULL,
    tip      DECIMAL(6, 2) NOT NULL DEFAULT 0,
    currency CHAR(3) NOT NULL,
    paid_at  DATETIME NOT NULL,
    CONSTRAINT payments_trip_fk FOREIGN KEY (trip_id) REFERENCES trips (id) ON DELETE CASCADE
);

-- Where each driver was, a partition for each month.
CREATE TABLE driver_pings (
    driver_id INT UNSIGNED NOT NULL,
    at        DATETIME NOT NULL,
    latitude  DECIMAL(8, 5) NOT NULL,
    longitude DECIMAL(8, 5) NOT NULL,
    speed_kmh SMALLINT UNSIGNED NOT NULL,
    PRIMARY KEY (driver_id, at)
)
PARTITION BY RANGE COLUMNS (at) (
    PARTITION p2024_04 VALUES LESS THAN ('2024-05-01'),
    PARTITION p2024_05 VALUES LESS THAN ('2024-06-01'),
    PARTITION p2024_06 VALUES LESS THAN ('2024-07-01'),
    PARTITION p_later VALUES LESS THAN (MAXVALUE)
);

INSERT INTO cities (name, country, timezone, base_fare, per_km) VALUES
    ('Tokyo', 'JP', 'Asia/Tokyo', 500.00, 320.00),
    ('Osaka', 'JP', 'Asia/Tokyo', 480.00, 300.00),
    ('Berlin', 'DE', 'Europe/Berlin', 3.90, 2.30),
    ('Paris', 'FR', 'Europe/Paris', 4.20, 2.10),
    ('Madrid', 'ES', 'Europe/Madrid', 3.10, 1.40),
    ('San Francisco', 'US', 'America/Los_Angeles', 4.50, 2.80);

INSERT INTO drivers (city_id, name, email, rating, languages, is_active, joined_on)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 60)
SELECT 1 + n % 6,
    CONCAT(ELT(1 + n % 10, 'Aiko', 'Ben', 'Carla', 'Daichi', 'Elena', 'Farid', 'Greta', 'Hiro', 'Ines', 'Jonas'), ' ',
        ELT(1 + n % 7, 'Sato', 'Müller', 'Dubois', 'García', 'Nguyen', 'Tanaka', 'O''Neil')),
    CONCAT('driver', n, '@rides.example'),
    -- A driver who has not driven yet has no rating.
    IF(n % 12 = 0, NULL, ROUND(3.5 + (n * 37 % 150) / 100, 2)),
    ELT(1 + n % 5, 'en', 'en,ja', 'en,de', 'fr', 'en,es'),
    n % 9 <> 0,
    DATE_ADD('2021-01-04', INTERVAL n * 17 DAY)
FROM seq;

INSERT INTO vehicles (plate, driver_id, model, seats, features)
SELECT CONCAT(ELT(1 + id % 4, 'TK', 'BR', 'PA', 'SF'), '-', LPAD(id * 173 % 10000, 4, '0')),
    id,
    ELT(1 + id % 6, 'Toyota Prius', 'Nissan Leaf', 'Volkswagen ID.4', 'Renault Zoe', 'Tesla Model 3', 'Toyota Sienna'),
    IF(id % 6 = 5, 7, 4),
    JSON_OBJECT('electric', id % 6 IN (1, 2, 3, 4), 'year', 2018 + id % 7,
        'tags', IF(id % 6 = 5, JSON_ARRAY('van', 'child-seat'), IF(id % 3 = 0, JSON_ARRAY('wheelchair'), JSON_ARRAY())))
FROM drivers;

INSERT INTO riders (id, email, name, home_city, created_at)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 400)
SELECT 1152921504606846976 * (1 + n % 7) + n * 104729,
    CONCAT('rider', n, '@mail.example'),
    CONCAT(ELT(1 + n % 8, 'Mika', 'Noah', 'Olga', 'Pablo', 'Quinn', 'Rin', 'Sara', 'Tom'), ' ', CHAR(65 + n % 26), '.'),
    IF(n % 11 = 0, NULL, 1 + n % 6),
    TIMESTAMPADD(HOUR, n * 19, '2022-03-01 08:00:00')
FROM seq;

INSERT INTO trips (id, number, rider_id, driver_id, city_id, status, requested_at, picked_up_at, dropped_off_at, distance_km, fare, note)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 6000)
SELECT 1152921504606846976 * (1 + n % 7) + n * 7919,
    NEXTVAL(trip_numbers),
    1152921504606846976 * (1 + (1 + n % 400) % 7) + (1 + n % 400) * 104729,
    -- A trip nobody took has no driver.
    IF(n % 23 = 0, NULL, 1 + n % 60),
    1 + n % 6,
    CASE WHEN n % 23 = 0 THEN 'canceled' WHEN n > 5990 THEN 'riding' WHEN n > 5980 THEN 'accepted' ELSE 'completed' END,
    TIMESTAMPADD(MINUTE, n * 37, '2024-04-01 05:00:00'),
    IF(n % 23 = 0 OR n > 5990, NULL, TIMESTAMPADD(MINUTE, n * 37 + 4 + n % 9, '2024-04-01 05:00:00')),
    IF(n % 23 = 0 OR n > 5980, NULL, TIMESTAMPADD(MINUTE, n * 37 + 12 + n % 41, '2024-04-01 05:00:00')),
    IF(n % 23 = 0 OR n > 5980, NULL, ROUND(1.2 + (n * 31 % 2400) / 100, 2)),
    IF(n % 23 = 0 OR n > 5980, NULL, ROUND(4.5 + (n * 31 % 2400) / 100 * 2.3, 2)),
    CASE WHEN n % 97 = 0 THEN 'Left a bag on the back seat — driver returned it.' WHEN n % 23 = 0 THEN 'No driver nearby' END
FROM seq;

INSERT INTO payments (trip_id, method, amount, tip, currency, paid_at)
SELECT t.id, ELT(1 + t.number % 3, 'card', 'wallet', 'cash'), t.fare, IF(t.number % 4 = 0, ROUND(t.fare * 0.1, 2), 0),
    ELT(t.city_id, 'JPY', 'JPY', 'EUR', 'EUR', 'EUR', 'USD'), TIMESTAMPADD(MINUTE, 1, t.dropped_off_at)
FROM trips t WHERE t.status = 'completed';

INSERT INTO driver_pings (driver_id, at, latitude, longitude, speed_kmh)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 20000)
SELECT 1 + n % 60, TIMESTAMPADD(SECOND, n * 331, '2024-04-01 00:00:00'),
    ROUND(35.6 + (n * 13 % 900) / 10000, 5), ROUND(139.6 + (n * 17 % 900) / 10000, 5), n * 7 % 90
FROM seq;

CREATE VIEW driver_earnings AS
SELECT d.id AS driver_id, d.name, c.name AS city, COUNT(t.id) AS trips, SUM(t.fare) AS fares, MAX(t.dropped_off_at) AS last_trip_at
FROM drivers d
JOIN cities c ON c.id = d.city_id
LEFT JOIN trips t ON t.driver_id = d.id AND t.status = 'completed'
GROUP BY d.id, d.name, c.name;
