-- The SQLite database: the file of a note-taking app, as an app on a desktop or a phone would keep one.
-- seed.py makes a new file of it. Nothing here is random, so every run leaves the same rows.

PRAGMA foreign_keys = ON;

CREATE TABLE notebooks (
    id         INTEGER PRIMARY KEY,
    parent_id  INTEGER REFERENCES notebooks (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE notes (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    notebook_id INTEGER NOT NULL REFERENCES notebooks (id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    body        TEXT NOT NULL DEFAULT '',
    is_pinned   BOOLEAN NOT NULL DEFAULT 0,
    is_archived BOOLEAN NOT NULL DEFAULT 0,
    word_count  INTEGER GENERATED ALWAYS AS (length(body) - length(replace(body, ' ', '')) + 1) VIRTUAL,
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL,
    deleted_at  DATETIME
);
CREATE INDEX notes_notebook_idx ON notes (notebook_id, updated_at DESC);
CREATE INDEX notes_title_idx ON notes (lower(title));
CREATE INDEX notes_pinned_idx ON notes (updated_at) WHERE is_pinned;

CREATE TABLE tags (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

-- Many to many, with no rowid of its own.
CREATE TABLE note_tags (
    note_id INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (note_id, tag_id)
) WITHOUT ROWID;

CREATE TABLE attachments (
    id        INTEGER PRIMARY KEY,
    note_id   INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    size      INTEGER NOT NULL,
    sha256    BLOB NOT NULL,
    thumbnail BLOB,
    metadata  JSON
);

-- Each version of a note, by a key of two columns.
CREATE TABLE revisions (
    note_id    INTEGER NOT NULL,
    revision   INTEGER NOT NULL,
    body       TEXT NOT NULL,
    saved_at   DATETIME NOT NULL,
    PRIMARY KEY (note_id, revision),
    FOREIGN KEY (note_id) REFERENCES notes (id) ON DELETE CASCADE
);

-- A reminder points at a version, by a foreign key of two columns.
CREATE TABLE reminders (
    id        INTEGER PRIMARY KEY,
    note_id   INTEGER NOT NULL,
    revision  INTEGER NOT NULL,
    remind_at DATETIME NOT NULL,
    done      BOOLEAN NOT NULL DEFAULT 0,
    FOREIGN KEY (note_id, revision) REFERENCES revisions (note_id, revision) ON DELETE CASCADE
);

-- A column with no type holds values of any: SQLite keeps each as what it was given.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value
) WITHOUT ROWID;

-- No key of its own to tell rows apart by.
CREATE TABLE sync_log (
    happened_at DATETIME NOT NULL,
    device      TEXT NOT NULL,
    action      TEXT NOT NULL,
    detail      TEXT
);

CREATE TABLE "Mixed Case Table" (
    "Id"         INTEGER PRIMARY KEY,
    "select"     TEXT,
    "with space" TEXT,
    "日本語の列"  TEXT
);

-- A column for each editor of a cell. SQLite has no enum, and holds a column to no type: the last row has what the others would refuse.
CREATE TABLE data_types (
    id            INTEGER PRIMARY KEY,
    label         TEXT NOT NULL,
    a_boolean     BOOLEAN,
    a_date        DATE,
    a_time        TIME,
    a_datetime    DATETIME,
    a_timestamptz TIMESTAMP WITH TIME ZONE,
    a_json        JSON,
    a_text        TEXT
);

CREATE TABLE empty_table (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL
);

INSERT INTO notebooks (id, parent_id, name, color, position, created_at) VALUES
    (1, NULL, 'Inbox', NULL, 0, '2023-01-01 09:00:00'),
    (2, NULL, 'Work', '#4a6fe3', 1, '2023-01-01 09:05:00'),
    (3, NULL, 'Personal', '#2f9461', 2, '2023-01-01 09:06:00'),
    (4, 2, 'Meetings', NULL, 0, '2023-01-03 10:00:00'),
    (5, 2, 'Projects', NULL, 1, '2023-01-03 10:01:00'),
    (6, 3, 'Recipes', '#d9a441', 0, '2023-02-10 19:30:00'),
    (7, 3, 'Travel', NULL, 1, '2023-03-21 08:15:00'),
    (8, 3, '日記', NULL, 2, '2023-04-01 22:00:00'),
    (9, 5, 'PixelRow', '#d1453b', 0, '2023-05-05 12:00:00');

WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 3000)
INSERT INTO notes (notebook_id, title, body, is_pinned, is_archived, created_at, updated_at, deleted_at)
SELECT
    1 + n % 9,
    CASE n % 8
        WHEN 0 THEN 'Meeting notes' WHEN 1 THEN 'Ideas for the weekend' WHEN 2 THEN 'Shopping list' WHEN 3 THEN 'Book quotes'
        WHEN 4 THEN 'Sourdough log' WHEN 5 THEN 'Packing list' WHEN 6 THEN '今日のこと' ELSE 'Things to look up'
    END || ' #' || n,
    CASE WHEN n % 13 = 0 THEN '' ELSE
        substr('Remember to follow up on this before the end of the week. It took longer than planned, and the next step is still open. ', 1, 40 + n % 80)
        || char(10) || char(10) || '- first point' || char(10) || '- second point ' || n
    END,
    n % 37 = 0,
    n % 11 = 0,
    datetime('2023-01-01 08:00:00', '+' || (n * 173) || ' minutes'),
    datetime('2023-01-01 08:00:00', '+' || (n * 173 + n % 5000) || ' minutes'),
    CASE WHEN n % 29 = 0 THEN datetime('2024-06-01 00:00:00', '+' || n || ' hours') END
FROM seq;

INSERT INTO tags (id, name) VALUES
    (1, 'todo'), (2, 'idea'), (3, 'reference'), (4, 'urgent'), (5, 'someday'), (6, 'recipe'), (7, 'travel'), (8, '読書'), (9, 'work'), (10, 'draft');

INSERT INTO note_tags (note_id, tag_id)
SELECT n.id, t.id FROM notes AS n JOIN tags AS t ON (n.id + t.id * 3) % 7 = 0;

INSERT INTO attachments (note_id, file_name, mime_type, size, sha256, thumbnail, metadata)
SELECT
    id,
    CASE id % 3 WHEN 0 THEN 'photo-' || id || '.jpg' WHEN 1 THEN 'scan ' || id || '.pdf' ELSE '録音-' || id || '.m4a' END,
    CASE id % 3 WHEN 0 THEN 'image/jpeg' WHEN 1 THEN 'application/pdf' ELSE 'audio/mp4' END,
    1024 + (id * 7919) % 5000000,
    unhex(printf('%064x', id * 2654435761)),
    CASE WHEN id % 3 = 0 THEN unhex('FFD8FFE000104A464946' || printf('%08x', id)) END,
    CASE id % 3
        WHEN 0 THEN json_object('width', 800 + id % 400, 'height', 600 + id % 300, 'camera', json_object('make', 'Pixel', 'iso', 100 * (1 + id % 8)))
        WHEN 1 THEN json_object('pages', 1 + id % 40)
    END
FROM notes WHERE id % 6 = 0;

INSERT INTO revisions (note_id, revision, body, saved_at)
SELECT n.id, r.value, 'Version ' || r.value || ' of note ' || n.id || '.', datetime(n.created_at, '+' || r.value || ' hours')
FROM notes AS n JOIN (SELECT 1 AS value UNION ALL SELECT 2 UNION ALL SELECT 3) AS r ON r.value <= 1 + n.id % 3
WHERE n.id % 4 = 0;

INSERT INTO reminders (note_id, revision, remind_at, done)
SELECT note_id, revision, datetime(saved_at, '+7 days'), note_id % 3 = 0 FROM revisions WHERE revision = 1 AND note_id % 16 = 0;

INSERT INTO settings (key, value) VALUES
    ('theme', 'dark'),
    ('font_size', 14),
    ('line_height', 1.5),
    ('sync_enabled', 1),
    ('last_sync', '2024-06-30 23:59:59'),
    ('device_id', x'0b7e4d3a6c1f4e529d7b2f1a8c9e5b40'),
    ('recent_notes', '[2997, 2998, 3000]'),
    ('license', NULL),
    ('schema_version', 7);

WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 400)
INSERT INTO sync_log
SELECT datetime('2024-06-01 00:00:00', '+' || (n * 11) || ' minutes'),
       CASE n % 3 WHEN 0 THEN 'laptop' WHEN 1 THEN 'phone' ELSE 'tablet' END,
       CASE n % 5 WHEN 0 THEN 'push' WHEN 1 THEN 'pull' WHEN 2 THEN 'pull' WHEN 3 THEN 'conflict' ELSE 'push' END,
       CASE WHEN n % 5 = 3 THEN 'note ' || n || ' changed on two devices' END
FROM seq;
INSERT INTO sync_log VALUES ('2024-06-05 00:00:00', 'phone', 'pull', 'This row is here twice.'), ('2024-06-05 00:00:00', 'phone', 'pull', 'This row is here twice.');

INSERT INTO data_types VALUES
    (1, 'ordinary values', 1, '2024-02-29', '13:45:10', '2024-02-29 13:45:10', '2026-03-04 05:06:07+09:00', '{"name": "PixelRow", "tags": ["db", "client"], "nested": {"depth": 2}}', '{"json": "in a column of text"}'),
    (2, 'all NULL', NULL, NULL, NULL, NULL, NULL, NULL, NULL),
    (3, 'false, and the first day', 0, '0001-01-01', '00:00:00', '0001-01-01 00:00:00', '0001-01-01 00:00:00+00:00', '[]', ''),
    (4, 'what no type holds SQLite to', 'yes', 'someday', 'noon', '0000-00-00 00:00:00', 'infinity', '{not json', 'plain text');

INSERT INTO "Mixed Case Table" VALUES (1, 'a keyword as a column', 'space in the name', '値'), (2, NULL, NULL, NULL);

CREATE VIEW active_notes AS
SELECT n.id, b.name AS notebook, n.title, n.word_count, n.updated_at
FROM notes AS n JOIN notebooks AS b ON b.id = n.notebook_id
WHERE n.deleted_at IS NULL AND NOT n.is_archived;

CREATE VIEW tag_counts AS
SELECT t.name AS tag, count(nt.note_id) AS notes
FROM tags AS t LEFT JOIN note_tags AS nt ON nt.tag_id = t.id
GROUP BY t.id;

CREATE TRIGGER notes_touch AFTER UPDATE OF title, body ON notes
BEGIN
    UPDATE notes SET updated_at = CURRENT_TIMESTAMP WHERE id = new.id;
END;

-- A virtual table, and the tables SQLite makes to hold it.
CREATE VIRTUAL TABLE notes_search USING fts5 (title, body, content = 'notes', content_rowid = 'id');
INSERT INTO notes_search (rowid, title, body) SELECT id, title, body FROM notes;

ANALYZE;
