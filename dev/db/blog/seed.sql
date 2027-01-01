-- The MySQL server: a blog, a company in the database hr, and in showcase one of everything that is awkward to show.
-- seed.sh drops every database before this runs. Nothing here is random, so every run leaves the same rows.

SET NAMES utf8mb4;
SET SESSION cte_max_recursion_depth = 1000000;

-- ---------------------------------------------------------------------------------------------------------------------
-- blog
-- ---------------------------------------------------------------------------------------------------------------------

CREATE DATABASE blog CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE blog;

CREATE TABLE users (
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username      VARCHAR(32) NOT NULL,
    email         VARCHAR(255) NOT NULL,
    display_name  VARCHAR(80) NOT NULL,
    role          ENUM('reader', 'author', 'editor', 'admin') NOT NULL DEFAULT 'reader',
    is_verified   TINYINT(1) NOT NULL DEFAULT 0,
    last_login_at DATETIME NULL,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY users_username_uq (username),
    UNIQUE KEY users_email_uq (email)
) COMMENT = 'People who can sign in. Some names are not ASCII on purpose.';

-- One to one.
CREATE TABLE profiles (
    user_id  INT UNSIGNED NOT NULL PRIMARY KEY,
    bio      TEXT NULL,
    website  VARCHAR(255) NULL,
    avatar   BLOB NULL,
    settings JSON NOT NULL,
    CONSTRAINT profiles_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE posts (
    id           INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    author_id    INT UNSIGNED NOT NULL,
    title        VARCHAR(200) NOT NULL,
    slug         VARCHAR(200) NOT NULL,
    body         MEDIUMTEXT NOT NULL,
    status       ENUM('draft', 'published', 'archived') NOT NULL DEFAULT 'draft',
    view_count   INT UNSIGNED NOT NULL DEFAULT 0,
    rating       DECIMAL(3, 2) NULL,
    published_at DATETIME NULL,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    word_count   INT GENERATED ALWAYS AS (CHAR_LENGTH(body) - CHAR_LENGTH(REPLACE(body, ' ', '')) + 1) STORED,
    UNIQUE KEY posts_slug_uq (slug),
    KEY posts_author_idx (author_id, published_at),
    FULLTEXT KEY posts_title_ft (title),
    CONSTRAINT posts_author_fk FOREIGN KEY (author_id) REFERENCES users (id)
);

-- A comment answers a post, and may answer another comment.
CREATE TABLE comments (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    post_id    INT UNSIGNED NOT NULL,
    user_id    INT UNSIGNED NULL,
    parent_id  BIGINT UNSIGNED NULL,
    body       TEXT NOT NULL,
    is_hidden  TINYINT(1) NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    KEY comments_post_idx (post_id, created_at),
    CONSTRAINT comments_post_fk FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT comments_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT comments_parent_fk FOREIGN KEY (parent_id) REFERENCES comments (id) ON DELETE CASCADE
);

CREATE TABLE tags (
    id   SMALLINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(40) NOT NULL,
    UNIQUE KEY tags_name_uq (name)
);

-- Many to many.
CREATE TABLE post_tags (
    post_id INT UNSIGNED NOT NULL,
    tag_id  SMALLINT UNSIGNED NOT NULL,
    PRIMARY KEY (post_id, tag_id),
    CONSTRAINT post_tags_post_fk FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    CONSTRAINT post_tags_tag_fk FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE
);

CREATE TABLE follows (
    follower_id INT UNSIGNED NOT NULL,
    followee_id INT UNSIGNED NOT NULL,
    followed_at DATETIME NOT NULL,
    PRIMARY KEY (follower_id, followee_id),
    CONSTRAINT follows_follower_fk FOREIGN KEY (follower_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT follows_followee_fk FOREIGN KEY (followee_id) REFERENCES users (id) ON DELETE CASCADE
);

INSERT INTO users (username, email, display_name, role, is_verified, last_login_at, created_at)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 300)
SELECT
    CONCAT('user', n),
    CONCAT('user', n, '@example.', ELT(1 + n % 4, 'com', 'org', 'jp', 'fr')),
    CONCAT(ELT(1 + n % 12, 'Alice', 'Björn', 'Chloé', 'Daisuke', 'Emeka', 'Fatima', 'Giulia', 'Hana', '陽菜', '蓮', 'Zoë', 'Łukasz'), ' ',
           ELT(1 + (n * 7) % 9, 'Smith', 'Müller', 'Tanaka', 'Okafor', 'Rossi', 'Novák', '田中', '高橋', 'O''Neil')),
    ELT(1 + n % 10, 'reader', 'reader', 'reader', 'reader', 'reader', 'author', 'author', 'author', 'editor', 'admin'),
    n % 5 <> 0,
    IF(n % 7 = 0, NULL, TIMESTAMPADD(MINUTE, n * 613, '2024-06-01 00:00:00')),
    TIMESTAMPADD(HOUR, n * 29, '2021-01-01 09:00:00')
FROM seq;

INSERT INTO profiles (user_id, bio, website, avatar, settings)
SELECT
    id,
    IF(id % 4 = 0, NULL, CONCAT('Writes about ', ELT(1 + id % 5, 'databases', 'cooking', 'travel', 'music', 'gardening'), '.\nJoined in ', YEAR(created_at), '.')),
    IF(id % 3 = 0, CONCAT('https://example.com/~', username), NULL),
    IF(id % 6 = 0, UNHEX(CONCAT('89504E470D0A1A0A', LPAD(HEX(id), 8, '0'))), NULL),
    JSON_OBJECT('theme', ELT(1 + id % 3, 'light', 'dark', 'system'), 'emails', JSON_OBJECT('digest', id % 2 = 0, 'mentions', TRUE), 'languages', JSON_ARRAY('en', ELT(1 + id % 3, 'ja', 'de', 'fr')))
FROM users
WHERE id % 10 <> 9;

INSERT INTO posts (author_id, title, slug, body, status, view_count, rating, published_at, created_at, updated_at)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 2000)
SELECT
    6 + 10 * (n % 30) + n % 5,
    CONCAT(ELT(1 + n % 8, 'Notes on', 'A short guide to', 'Why I stopped', 'Ten things about', 'Getting started with', 'The trouble with', 'In praise of', '入門:'), ' ',
           ELT(1 + (n * 3) % 9, 'indexes', 'sourdough', 'night trains', 'modular synths', 'tomatoes', 'query plans', 'cast iron', 'slow travel', 'データベース'), ' (', n, ')'),
    CONCAT('post-', n),
    CONCAT(REPEAT('This is a paragraph of a post, long enough to wrap in a cell. ', 2 + n % 15), '\n\n', REPEAT('And another one after an empty line. ', 1 + n % 7)),
    ELT(1 + n % 6, 'published', 'published', 'published', 'published', 'draft', 'archived'),
    (n * 7919) % 100000,
    IF(n % 6 = 4, NULL, ROUND(1 + ((n * 37) % 400) / 100, 2)),
    IF(n % 6 = 4, NULL, TIMESTAMPADD(HOUR, n * 11, '2022-01-01 07:30:00')),
    TIMESTAMPADD(HOUR, n * 11 - 5, '2022-01-01 07:30:00'),
    TIMESTAMPADD(HOUR, n * 11 + (n % 100) * 24, '2022-01-01 07:30:00')
FROM seq;

-- The comments that answer a post come first, so that those answering a comment find one.
INSERT INTO comments (post_id, user_id, parent_id, body, is_hidden, created_at)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 6000)
SELECT
    1 + (n * 13) % 2000,
    IF(n % 23 = 0, NULL, 1 + (n * 7) % 300),
    NULL,
    ELT(1 + n % 6, 'Thanks for writing this up.', 'I disagree with the second point.', 'Could you say more about the last part?', 'ありがとうございます!', 'Same here. 👍', 'First!\nSecond line.'),
    n % 41 = 0,
    TIMESTAMPADD(MINUTE, n * 71, '2022-02-01 00:00:00')
FROM seq;

INSERT INTO comments (post_id, user_id, parent_id, body, is_hidden, created_at)
SELECT c.post_id, 1 + (c.id * 11) % 300, c.id, CONCAT('Replying to comment ', c.id, ': good point.'), 0, TIMESTAMPADD(MINUTE, 45, c.created_at)
FROM comments AS c
WHERE c.id % 3 = 0;

INSERT INTO tags (name) VALUES
    ('databases'), ('postgresql'), ('mysql'), ('cooking'), ('baking'), ('travel'), ('trains'), ('music'), ('synths'), ('gardening'),
    ('opinion'), ('tutorial'), ('日本語'), ('long-read'), ('news');

INSERT INTO post_tags (post_id, tag_id)
SELECT p.id, t.id
FROM posts AS p
JOIN tags AS t ON (p.id + t.id * 3) % 7 = 0;

INSERT INTO follows (follower_id, followee_id, followed_at)
SELECT a.id, b.id, TIMESTAMPADD(HOUR, a.id * b.id % 9000, '2023-01-01 00:00:00')
FROM users AS a
JOIN users AS b ON b.id <> a.id AND (a.id * 31 + b.id * 17) % 53 = 0;

CREATE VIEW published_posts AS
SELECT p.id, p.title, u.display_name AS author, p.published_at, p.view_count
FROM posts AS p
JOIN users AS u ON u.id = p.author_id
WHERE p.status = 'published';

CREATE VIEW author_stats AS
SELECT u.id AS user_id, u.display_name, COUNT(p.id) AS posts, COALESCE(SUM(p.view_count), 0) AS views, MAX(p.published_at) AS last_published_at
FROM users AS u
LEFT JOIN posts AS p ON p.author_id = u.id
WHERE u.role <> 'reader'
GROUP BY u.id;

-- ---------------------------------------------------------------------------------------------------------------------
-- hr: a company
-- ---------------------------------------------------------------------------------------------------------------------

CREATE DATABASE hr CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE hr;

CREATE TABLE locations (
    id       SMALLINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    city     VARCHAR(60) NOT NULL,
    country  CHAR(2) NOT NULL,
    timezone VARCHAR(40) NOT NULL
);

CREATE TABLE departments (
    id          SMALLINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(60) NOT NULL,
    location_id SMALLINT UNSIGNED NOT NULL,
    budget      DECIMAL(14, 2) NOT NULL,
    UNIQUE KEY departments_name_uq (name),
    CONSTRAINT departments_location_fk FOREIGN KEY (location_id) REFERENCES locations (id)
);

-- An employee reports to another employee.
CREATE TABLE employees (
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    employee_no   CHAR(8) NOT NULL,
    first_name    VARCHAR(40) NOT NULL,
    last_name     VARCHAR(40) NOT NULL,
    email         VARCHAR(120) NOT NULL,
    department_id SMALLINT UNSIGNED NOT NULL,
    manager_id    INT UNSIGNED NULL,
    title         VARCHAR(60) NOT NULL,
    employment    ENUM('full_time', 'part_time', 'contractor', 'intern') NOT NULL,
    skills        SET('go', 'sql', 'design', 'sales', 'support', 'finance') NOT NULL DEFAULT '',
    hired_on      DATE NOT NULL,
    left_on       DATE NULL,
    UNIQUE KEY employees_no_uq (employee_no),
    UNIQUE KEY employees_email_uq (email),
    KEY employees_department_idx (department_id),
    CONSTRAINT employees_department_fk FOREIGN KEY (department_id) REFERENCES departments (id),
    CONSTRAINT employees_manager_fk FOREIGN KEY (manager_id) REFERENCES employees (id) ON DELETE SET NULL
);

CREATE TABLE salaries (
    employee_id INT UNSIGNED NOT NULL,
    from_date   DATE NOT NULL,
    to_date     DATE NULL,
    amount      DECIMAL(10, 2) NOT NULL,
    currency    CHAR(3) NOT NULL,
    PRIMARY KEY (employee_id, from_date),
    CONSTRAINT salaries_employee_fk FOREIGN KEY (employee_id) REFERENCES employees (id) ON DELETE CASCADE
);

CREATE TABLE time_off (
    id          INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    employee_id INT UNSIGNED NOT NULL,
    approved_by INT UNSIGNED NULL,
    kind        ENUM('vacation', 'sick', 'parental', 'unpaid') NOT NULL,
    starts_on   DATE NOT NULL,
    ends_on     DATE NOT NULL,
    note        VARCHAR(200) NULL,
    CONSTRAINT time_off_employee_fk FOREIGN KEY (employee_id) REFERENCES employees (id) ON DELETE CASCADE,
    CONSTRAINT time_off_approver_fk FOREIGN KEY (approved_by) REFERENCES employees (id) ON DELETE SET NULL,
    CONSTRAINT time_off_dates_ck CHECK (ends_on >= starts_on)
);

INSERT INTO locations (city, country, timezone) VALUES
    ('Tokyo', 'JP', 'Asia/Tokyo'), ('Berlin', 'DE', 'Europe/Berlin'), ('Austin', 'US', 'America/Chicago'), ('Lagos', 'NG', 'Africa/Lagos'), ('São Paulo', 'BR', 'America/Sao_Paulo');

INSERT INTO departments (name, location_id, budget) VALUES
    ('Engineering', 1, 4200000.00), ('Design', 2, 900000.00), ('Sales', 3, 2500000.00), ('Support', 4, 800000.00),
    ('Finance', 2, 650000.00), ('People', 3, 500000.00), ('Marketing', 5, 1200000.00), ('Research', 1, 1800000.00);

-- The first eight lead the departments and report to nobody. Everybody else reports to somebody hired before them.
INSERT INTO employees (employee_no, first_name, last_name, email, department_id, manager_id, title, employment, skills, hired_on, left_on)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 1000)
SELECT
    CONCAT('E', LPAD(n, 7, '0')),
    ELT(1 + n % 12, 'Aiko', 'Ben', 'Chidi', 'Dana', 'Emil', 'Freya', 'Gustavo', 'Haruto', 'Ines', 'Jun', '美咲', 'Zofia'),
    ELT(1 + (n * 5) % 11, 'Abe', 'Bauer', 'Costa', 'Eze', 'Ferreira', 'Huber', 'Kimura', 'Lopez', 'Meyer', '山本', 'Zielińska'),
    CONCAT('employee', n, '@pixelrow.example'),
    1 + (n - 1) % 8,
    NULL,
    IF(n <= 8, 'Head of Department', ELT(1 + n % 5, 'Associate', 'Specialist', 'Senior Specialist', 'Lead', 'Principal')),
    ELT(1 + n % 10, 'full_time', 'full_time', 'full_time', 'full_time', 'full_time', 'full_time', 'part_time', 'contractor', 'contractor', 'intern'),
    ELT(1 + n % 7, 'go,sql', 'design', 'sales', 'support', 'finance,sql', '', 'go,sql,design'),
    DATE_ADD('2012-01-02', INTERVAL n * 4 DAY),
    IF(n % 17 = 0, DATE_ADD('2012-01-02', INTERVAL n * 4 + 700 DAY), NULL)
FROM seq;

UPDATE employees SET manager_id = IF(id <= 72, 1 + (id - 1) % 8, 9 + (id * 7) % 64) WHERE id > 8;

INSERT INTO salaries (employee_id, from_date, to_date, amount, currency)
SELECT e.id, DATE_ADD(e.hired_on, INTERVAL k.k YEAR), IF(k.k = 2, NULL, DATE_ADD(e.hired_on, INTERVAL k.k + 1 YEAR)),
       ROUND(38000 + (e.id * 977) % 90000 + k.k * 3500, 2), ELT(1 + e.department_id % 4, 'JPY', 'EUR', 'USD', 'BRL')
FROM employees AS e
CROSS JOIN (SELECT 0 AS k UNION ALL SELECT 1 UNION ALL SELECT 2) AS k;

INSERT INTO time_off (employee_id, approved_by, kind, starts_on, ends_on, note)
SELECT e.id, e.manager_id, ELT(1 + e.id % 6, 'vacation', 'vacation', 'vacation', 'sick', 'parental', 'unpaid'),
       DATE_ADD('2024-01-08', INTERVAL e.id % 300 DAY), DATE_ADD('2024-01-08', INTERVAL e.id % 300 + e.id % 9 DAY),
       IF(e.id % 8 = 0, 'Back on the Monday after.', NULL)
FROM employees AS e
WHERE e.id % 2 = 0;

CREATE VIEW headcount AS
SELECT d.name AS department, l.city, COUNT(e.id) AS employees, SUM(e.left_on IS NULL) AS current
FROM departments AS d
JOIN locations AS l ON l.id = d.location_id
LEFT JOIN employees AS e ON e.department_id = d.id
GROUP BY d.id;

CREATE VIEW current_salaries AS
SELECT e.id AS employee_id, CONCAT(e.first_name, ' ', e.last_name) AS name, s.amount, s.currency
FROM employees AS e
JOIN salaries AS s ON s.employee_id = e.id AND s.to_date IS NULL;

-- A trigger, made once the rows are in, so it changes none.
DELIMITER //
CREATE TRIGGER salaries_amount BEFORE INSERT ON salaries
FOR EACH ROW
BEGIN
    IF NEW.amount <= 0 THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'a salary is more than nothing';
    END IF;
END//
DELIMITER ;

-- ---------------------------------------------------------------------------------------------------------------------
-- showcase: one table for each thing that is awkward to show
-- ---------------------------------------------------------------------------------------------------------------------

CREATE DATABASE showcase CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE showcase;

CREATE TABLE data_types (
    id            INT NOT NULL PRIMARY KEY,
    label         VARCHAR(40) NOT NULL,
    a_tinyint     TINYINT,
    a_utinyint    TINYINT UNSIGNED,
    a_bigint      BIGINT,
    a_ubigint     BIGINT UNSIGNED,
    a_decimal     DECIMAL(30, 10),
    a_float       FLOAT,
    a_double      DOUBLE,
    a_bit         BIT(8),
    a_bool        BOOLEAN,
    a_char        CHAR(8),
    a_varchar     VARCHAR(60),
    a_text        TEXT,
    a_binary      BINARY(4),
    a_varbinary   VARBINARY(16),
    a_blob        BLOB,
    a_date        DATE,
    a_time        TIME(3),
    a_datetime    DATETIME(6),
    a_timestamp   TIMESTAMP NULL,
    a_year        YEAR,
    an_enum       ENUM('small', 'medium', 'large'),
    a_set         SET('read', 'write', 'execute'),
    a_json        JSON,
    a_point       POINT
);

INSERT INTO data_types VALUES
    (1, 'ordinary values', 12, 200, 1234567890123, 1234567890123, 12345.6789, 3.14, 2.718281828459045, b'10101010', TRUE,
        'abc', 'varchar value', 'Some ordinary text.', X'DEADBEEF', X'CAFEBABE', X'00010203FF',
        '2024-02-29', '13:45:10.123', '2024-02-29 13:45:10.123456', '2024-02-29 13:45:10', 2024, 'medium', 'read,write',
        '{"name": "PixelRow", "tags": ["db", "client"], "nested": {"depth": 2}}', ST_GeomFromText('POINT(139.69 35.68)')),
    (2, 'all NULL', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
    (3, 'extremes', -128, 255, -9223372036854775808, 18446744073709551615, 99999999999999999999.9999999999, -3.40282e38, 1.7976931348623157e308, b'11111111', FALSE,
        '', '', '', X'00000000', X'', X'',
        '1000-01-01', '-838:59:59.000', '9999-12-31 23:59:59.999999', '1970-01-01 00:00:01', 1901, 'small', '',
        '[]', ST_GeomFromText('POINT(0 0)')),
    (4, 'text that is hard to show', 0, 0, 0, 0, 0, 0, 0, b'00000000', TRUE,
        'tab	here', '  padded with spaces  ', 'Line one\nLine two\n\tindented line three\r\nWindows line', X'00010203', X'00FF00FF', X'89504E470D0A1A0A',
        '2024-12-31', '23:59:59.999', '2024-12-31 23:59:59.999999', '2024-12-31 23:59:59', 2155, 'large', 'read,write,execute',
        '{"emoji": "🐬", "quote": "she said \\"hi\\"", "日本語": "キー"}', ST_GeomFromText('POINT(-180 -90)')),
    (5, 'other scripts', 1, 1, 1, 1, 1, 1, 1, b'00000001', TRUE,
        '日本語', 'Ελληνικά', 'こんにちは世界 · مرحبا بالعالم · שלום עולם · Привет, мир · 👩‍👩‍👧‍👦 🇯🇵 · ｆｕｌｌｗｉｄｔｈ', X'E3818200', X'E38182', X'E38182E38184',
        '2024-01-01', '09:00:00.000', '2024-01-01 09:00:00.000000', '2024-01-01 09:00:00', 2024, 'medium', 'execute',
        '{"挨拶": "こんにちは", "rtl": "مرحبا"}', ST_GeomFromText('POINT(1 1)'));

-- Names that have to be quoted, and names of columns that are keywords.
CREATE TABLE `Mixed Case Table` (
    `Id`         INT NOT NULL PRIMARY KEY,
    `select`     VARCHAR(40),
    `order`      INT,
    `with space` VARCHAR(40),
    `日本語の列`  VARCHAR(40)
);
INSERT INTO `Mixed Case Table` VALUES (1, 'a keyword as a column', 1, 'space in the name', '値'), (2, NULL, 2, NULL, NULL);

-- No key: rows of it cannot be told apart, so the app does not offer to edit them.
CREATE TABLE no_primary_key (
    logged_at DATETIME NOT NULL,
    level     VARCHAR(8) NOT NULL,
    message   VARCHAR(200) NOT NULL
);
INSERT INTO no_primary_key
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 300)
SELECT TIMESTAMPADD(SECOND, n * 13, '2024-05-01 00:00:00'), ELT(1 + n % 5, 'debug', 'info', 'info', 'warn', 'error'), CONCAT('Message number ', n) FROM seq;
INSERT INTO no_primary_key VALUES ('2024-05-02 00:00:00', 'info', 'This row is here twice.'), ('2024-05-02 00:00:00', 'info', 'This row is here twice.');

CREATE TABLE empty_table (
    id         INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(80) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Enough rows that they are read a page at a time.
CREATE TABLE many_rows (
    id         BIGINT NOT NULL PRIMARY KEY,
    bucket     INT NOT NULL,
    label      VARCHAR(40) NOT NULL,
    amount     DECIMAL(12, 2) NOT NULL,
    created_at DATETIME NOT NULL,
    KEY many_rows_bucket_idx (bucket)
);
INSERT INTO many_rows
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 200000)
SELECT n, n % 1000, CONCAT('row ', n), ROUND((n * 7919 % 1000000) / 100, 2), TIMESTAMPADD(MINUTE, n, '2020-01-01 00:00:00') FROM seq;

-- A function and a procedure.
DELIMITER //
CREATE FUNCTION bucket_of(n INT) RETURNS INT DETERMINISTIC NO SQL
RETURN n % 1000//

CREATE PROCEDURE empty_bucket(IN which INT)
BEGIN
    DELETE FROM many_rows WHERE bucket = which;
END//
DELIMITER ;

-- A trigger whose name has to be quoted. It changes no row: it only leaves the session a note of the last one changed.
CREATE TRIGGER `Mixed Case Trigger` AFTER UPDATE ON `Mixed Case Table`
FOR EACH ROW SET @last_changed = NEW.`Id`;
