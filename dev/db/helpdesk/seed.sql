-- The MariaDB server: the tickets of a support team, with what MariaDB has and MySQL has not.
-- seed.sh drops every database before this runs. Nothing here is random, so every run leaves the same rows.

SET NAMES utf8mb4;

CREATE DATABASE helpdesk CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE helpdesk;

CREATE TABLE organizations (
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(120) NOT NULL,
    domain     VARCHAR(120) NOT NULL,
    plan       ENUM('free', 'team', 'business', 'enterprise') NOT NULL DEFAULT 'free',
    seats      SMALLINT UNSIGNED NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL,
    UNIQUE KEY organizations_domain_uq (domain)
) COMMENT = 'The companies that write in.';

CREATE TABLE customers (
    id              INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    organization_id INT UNSIGNED NULL,
    email           VARCHAR(255) NOT NULL,
    name            VARCHAR(120) NOT NULL,
    locale          CHAR(5) NOT NULL DEFAULT 'en-US',
    last_seen_ip    INET6 NULL,
    created_at      DATETIME NOT NULL,
    UNIQUE KEY customers_email_uq (email),
    CONSTRAINT customers_organization_fk FOREIGN KEY (organization_id) REFERENCES organizations (id) ON DELETE SET NULL
);

-- An agent reports to another agent.
CREATE TABLE agents (
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lead_id    INT UNSIGNED NULL,
    email      VARCHAR(255) NOT NULL,
    name       VARCHAR(120) NOT NULL,
    team       ENUM('billing', 'technical', 'onboarding', 'escalations') NOT NULL,
    skills     SET('sql', 'api', 'billing', 'ja', 'de', 'fr') NOT NULL DEFAULT '',
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    -- Left out of SELECT * unless it is named.
    api_token  UUID INVISIBLE DEFAULT NULL,
    hired_on   DATE NOT NULL,
    UNIQUE KEY agents_email_uq (email),
    CONSTRAINT agents_lead_fk FOREIGN KEY (lead_id) REFERENCES agents (id) ON DELETE SET NULL
);

CREATE TABLE sla_policies (
    plan               ENUM('free', 'team', 'business', 'enterprise') NOT NULL,
    priority           ENUM('low', 'normal', 'high', 'urgent') NOT NULL,
    first_reply_within TIME NOT NULL,
    resolve_within     TIME NOT NULL,
    PRIMARY KEY (plan, priority)
);

-- Ticket numbers come from a sequence, which MariaDB lists among the tables and the app in a folder of its own.
CREATE SEQUENCE ticket_numbers START WITH 10001 INCREMENT BY 1;

-- Every earlier state of a ticket is kept: SELECT … FOR SYSTEM_TIME ALL shows them.
CREATE TABLE tickets (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    number        INT UNSIGNED NOT NULL,
    customer_id   INT UNSIGNED NOT NULL,
    assignee_id   INT UNSIGNED NULL,
    subject       VARCHAR(200) NOT NULL,
    status        ENUM('new', 'open', 'pending', 'solved', 'closed') NOT NULL DEFAULT 'new',
    priority      ENUM('low', 'normal', 'high', 'urgent') NOT NULL DEFAULT 'normal',
    channel       ENUM('email', 'chat', 'phone', 'web') NOT NULL,
    custom_fields JSON NULL CHECK (JSON_VALID(custom_fields)),
    opened_at     DATETIME NOT NULL,
    first_reply_at DATETIME NULL,
    solved_at     DATETIME NULL,
    hours_open    INT AS (TIMESTAMPDIFF(HOUR, opened_at, solved_at)) VIRTUAL,
    UNIQUE KEY tickets_number_uq (number),
    KEY tickets_status_idx (status, priority),
    KEY tickets_customer_idx (customer_id, opened_at),
    CONSTRAINT tickets_customer_fk FOREIGN KEY (customer_id) REFERENCES customers (id),
    CONSTRAINT tickets_assignee_fk FOREIGN KEY (assignee_id) REFERENCES agents (id) ON DELETE SET NULL
) WITH SYSTEM VERSIONING;

-- A message is written by a customer or by an agent: one of the two is NULL.
CREATE TABLE messages (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ticket_id   BIGINT UNSIGNED NOT NULL,
    customer_id INT UNSIGNED NULL,
    agent_id    INT UNSIGNED NULL,
    is_internal BOOLEAN NOT NULL DEFAULT FALSE,
    body        TEXT NOT NULL,
    sent_at     DATETIME NOT NULL,
    KEY messages_ticket_idx (ticket_id, sent_at),
    FULLTEXT KEY messages_body_ft (body),
    CONSTRAINT messages_ticket_fk FOREIGN KEY (ticket_id) REFERENCES tickets (id) ON DELETE CASCADE,
    CONSTRAINT messages_customer_fk FOREIGN KEY (customer_id) REFERENCES customers (id) ON DELETE SET NULL,
    CONSTRAINT messages_agent_fk FOREIGN KEY (agent_id) REFERENCES agents (id) ON DELETE SET NULL
);

CREATE TABLE attachments (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    message_id BIGINT UNSIGNED NOT NULL,
    file_name  VARCHAR(255) NOT NULL,
    mime_type  VARCHAR(80) NOT NULL,
    size       INT UNSIGNED NOT NULL,
    checksum   BINARY(16) NOT NULL,
    preview    BLOB NULL,
    CONSTRAINT attachments_message_fk FOREIGN KEY (message_id) REFERENCES messages (id) ON DELETE CASCADE
);

CREATE TABLE labels (
    id    SMALLINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name  VARCHAR(40) NOT NULL,
    color CHAR(7) NOT NULL,
    UNIQUE KEY labels_name_uq (name)
);

-- Many to many.
CREATE TABLE ticket_labels (
    ticket_id BIGINT UNSIGNED NOT NULL,
    label_id  SMALLINT UNSIGNED NOT NULL,
    PRIMARY KEY (ticket_id, label_id),
    CONSTRAINT ticket_labels_ticket_fk FOREIGN KEY (ticket_id) REFERENCES tickets (id) ON DELETE CASCADE,
    CONSTRAINT ticket_labels_label_fk FOREIGN KEY (label_id) REFERENCES labels (id) ON DELETE CASCADE
);

CREATE TABLE satisfaction_ratings (
    ticket_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    score     TINYINT UNSIGNED NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment   VARCHAR(500) NULL,
    rated_at  DATETIME NOT NULL,
    CONSTRAINT satisfaction_ratings_ticket_fk FOREIGN KEY (ticket_id) REFERENCES tickets (id) ON DELETE CASCADE
);

-- seq_1_to_N is a table MariaDB makes up on the spot, of the numbers from 1 to N.

INSERT INTO organizations (name, domain, plan, seats, created_at)
SELECT
    CONCAT(ELT(1 + seq % 10, 'Northwind', 'Apex', 'Globex', 'Initech', 'Umbrella', 'Hooli', 'Stark', 'Wayne', '富士', 'Müller'), ' ',
           ELT(1 + (seq * 3) % 6, 'Labs', 'Trading', 'Systems', 'Logistics', 'Studio', '商事'), ' ', seq),
    CONCAT('org', seq, '.example'),
    ELT(1 + seq % 7, 'free', 'free', 'team', 'team', 'business', 'business', 'enterprise'),
    1 + (seq * 37) % 400,
    TIMESTAMPADD(HOUR, seq * 53, '2021-03-01 09:00:00')
FROM seq_1_to_120;

INSERT INTO customers (organization_id, email, name, locale, last_seen_ip, created_at)
SELECT
    IF(seq % 9 = 0, NULL, 1 + (seq * 7) % 120),
    CONCAT('person', seq, '@', IF(seq % 9 = 0, 'mail.example', CONCAT('org', 1 + (seq * 7) % 120, '.example'))),
    CONCAT(ELT(1 + seq % 12, 'Amara', 'Bruno', 'Chiara', 'Dong-hyun', 'Eszter', 'Felipe', 'Greta', 'Hiro', '結衣', '大翔', 'Zoë', 'Øystein'), ' ',
           ELT(1 + (seq * 5) % 9, 'Adeyemi', 'Becker', 'Conti', 'Dvořák', 'Ekström', 'Fernández', '小林', '渡辺', 'O''Hara')),
    ELT(1 + seq % 5, 'en-US', 'en-GB', 'ja-JP', 'de-DE', 'fr-FR'),
    CASE seq % 4 WHEN 0 THEN NULL WHEN 1 THEN CONCAT('2001:db8::', HEX(seq)) ELSE CONCAT('::ffff:203.0.113.', seq % 255) END,
    TIMESTAMPADD(HOUR, seq * 17, '2021-06-01 08:00:00')
FROM seq_1_to_1500;

INSERT INTO agents (lead_id, email, name, team, skills, is_active, api_token, hired_on)
SELECT
    NULL,
    CONCAT('agent', seq, '@pixelrow.example'),
    CONCAT(ELT(1 + seq % 8, 'Ada', 'Bashir', 'Carmen', 'Daichi', 'Elif', 'Finn', 'Gabriela', '千尋'), ' ', ELT(1 + (seq * 3) % 5, 'Lindqvist', 'Mensah', 'Novak', 'Okada', 'Petit')),
    ELT(1 + seq % 4, 'billing', 'technical', 'onboarding', 'escalations'),
    ELT(1 + seq % 6, 'sql,api', 'billing', 'ja,api', 'de,fr', '', 'sql,api,billing'),
    seq % 13 <> 0,
    IF(seq % 3 = 0, NULL, CAST(CONCAT(LPAD(HEX(seq * 2654435761), 8, '0'), '-0000-4000-8000-', LPAD(HEX(seq), 12, '0')) AS UUID)),
    DATE_ADD('2019-04-01', INTERVAL seq * 31 DAY)
FROM seq_1_to_40;
-- The first four lead the teams and report to nobody.
UPDATE agents SET lead_id = 1 + (id - 1) % 4 WHERE id > 4;

INSERT INTO sla_policies VALUES
    ('free', 'low', '72:00:00', '240:00:00'), ('free', 'normal', '48:00:00', '168:00:00'), ('free', 'high', '24:00:00', '120:00:00'), ('free', 'urgent', '12:00:00', '72:00:00'),
    ('team', 'low', '48:00:00', '168:00:00'), ('team', 'normal', '24:00:00', '96:00:00'), ('team', 'high', '8:00:00', '48:00:00'), ('team', 'urgent', '4:00:00', '24:00:00'),
    ('business', 'low', '24:00:00', '96:00:00'), ('business', 'normal', '8:00:00', '48:00:00'), ('business', 'high', '4:00:00', '24:00:00'), ('business', 'urgent', '1:00:00', '8:00:00'),
    ('enterprise', 'low', '8:00:00', '48:00:00'), ('enterprise', 'normal', '4:00:00', '24:00:00'), ('enterprise', 'high', '1:00:00', '8:00:00'), ('enterprise', 'urgent', '0:15:00', '4:00:00');

INSERT INTO tickets (number, customer_id, assignee_id, subject, status, priority, channel, custom_fields, opened_at, first_reply_at, solved_at)
SELECT
    NEXTVAL(ticket_numbers),
    1 + (seq * 11) % 1500,
    IF(seq % 10 = 0, NULL, 1 + (seq * 3) % 40),
    CONCAT(ELT(1 + seq % 9, 'Cannot sign in after', 'Invoice is wrong for', 'How do I export', 'Feature request:', 'Slow dashboard since', 'Webhook fails with 500 on', '請求書について:', 'Refund for', 'API rate limit on'),
           ' ', ELT(1 + (seq * 5) % 6, 'the last update', 'March', 'my reports', 'dark mode', 'the EU region', 'order'), ' (', seq, ')'),
    ELT(1 + seq % 10, 'closed', 'closed', 'closed', 'closed', 'solved', 'solved', 'pending', 'open', 'open', 'new'),
    ELT(1 + (seq * 7) % 8, 'low', 'normal', 'normal', 'normal', 'normal', 'high', 'high', 'urgent'),
    ELT(1 + seq % 4, 'email', 'chat', 'web', 'phone'),
    IF(seq % 3 = 0, NULL, JSON_OBJECT('browser', ELT(1 + seq % 3, 'Firefox', 'Safari', 'Chrome'), 'app_version', CONCAT('4.', seq % 20, '.', seq % 7), 'beta', seq % 5 = 0)),
    TIMESTAMPADD(MINUTE, seq * 137, '2023-01-02 08:00:00'),
    IF(seq % 10 = 9, NULL, TIMESTAMPADD(MINUTE, seq * 137 + 5 + (seq * 13) % 900, '2023-01-02 08:00:00')),
    IF(seq % 10 < 6, TIMESTAMPADD(MINUTE, seq * 137 + 60 + (seq * 29) % 9000, '2023-01-02 08:00:00'), NULL)
FROM seq_1_to_6000;

-- Some tickets changed hands, which leaves their earlier state in the history.
UPDATE tickets SET priority = 'urgent', assignee_id = 4 WHERE id % 250 = 0;

INSERT INTO messages (ticket_id, customer_id, agent_id, is_internal, body, sent_at)
SELECT t.id, t.customer_id, NULL, FALSE,
       CONCAT('Hello,\n\n', ELT(1 + t.id % 4, 'This started yesterday and I have tried signing out and in again.', 'Could you look into this for me? It blocks our month end.', 'ご確認をお願いします。', 'I attached a screenshot of what I see.'), '\n\nThanks'),
       t.opened_at
FROM tickets AS t;

INSERT INTO messages (ticket_id, customer_id, agent_id, is_internal, body, sent_at)
SELECT t.id, NULL, t.assignee_id, t.id % 6 = 0,
       IF(t.id % 6 = 0, 'Internal note: looks like the same cause as last week. Checking with the team.', CONCAT('Hi, thanks for writing in. ', REPEAT('We are looking into it and will get back to you shortly. ', 1 + t.id % 4))),
       t.first_reply_at
FROM tickets AS t
WHERE t.first_reply_at IS NOT NULL AND t.assignee_id IS NOT NULL;

INSERT INTO attachments (message_id, file_name, mime_type, size, checksum, preview)
SELECT id, CONCAT(ELT(1 + id % 3, 'screenshot-', 'invoice-', 'ログ-'), id, ELT(1 + id % 3, '.png', '.pdf', '.txt')), ELT(1 + id % 3, 'image/png', 'application/pdf', 'text/plain'),
       2048 + (id * 7919) % 4000000, UNHEX(MD5(CONCAT('file-', id))), IF(id % 3 = 0, UNHEX(CONCAT('89504E470D0A1A0A', LPAD(HEX(id), 8, '0'))), NULL)
FROM messages WHERE id % 9 = 0;

INSERT INTO labels (name, color) VALUES
    ('bug', '#d1453b'), ('billing', '#b7791f'), ('how-to', '#4a6fe3'), ('feature-request', '#2f9461'), ('outage', '#7c3aed'), ('vip', '#d9a441'), ('翻訳', '#8a8f99'), ('spam', '#2b2d31');

INSERT INTO ticket_labels (ticket_id, label_id)
SELECT t.id, l.id FROM tickets AS t JOIN labels AS l ON (t.id + l.id * 5) % 11 = 0;

INSERT INTO satisfaction_ratings (ticket_id, score, comment, rated_at)
SELECT id, 1 + (id * 7) % 5, ELT(1 + id % 5, NULL, 'Quick and clear, thank you.', NULL, 'Took a few days, but it got solved.', '助かりました。'), TIMESTAMPADD(HOUR, 6, solved_at)
FROM tickets WHERE solved_at IS NOT NULL AND id % 3 = 0;

CREATE VIEW open_tickets AS
SELECT t.number, t.subject, t.status, t.priority, c.name AS customer, a.name AS assignee, t.opened_at
FROM tickets AS t
JOIN customers AS c ON c.id = t.customer_id
LEFT JOIN agents AS a ON a.id = t.assignee_id
WHERE t.status IN ('new', 'open', 'pending');

CREATE VIEW agent_workload AS
SELECT a.id AS agent_id, a.name, a.team, COUNT(t.id) AS tickets, SUM(t.status IN ('new', 'open', 'pending')) AS unsolved, ROUND(AVG(t.hours_open), 1) AS average_hours
FROM agents AS a
LEFT JOIN tickets AS t ON t.assignee_id = a.id
GROUP BY a.id;

-- A trigger, made once the rows are in, so it changes none.
DELIMITER //
CREATE TRIGGER satisfaction_ratings_solved BEFORE INSERT ON satisfaction_ratings
FOR EACH ROW
BEGIN
    IF (SELECT solved_at FROM tickets WHERE id = NEW.ticket_id) IS NULL THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'a ticket is rated once it is solved';
    END IF;
END//
DELIMITER ;
