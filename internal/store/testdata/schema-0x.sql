-- The schema of atask 0.x: the SQL of internal/store/migrate.go at fea10c2,
-- one block per user_version. Test data for `atask migrate`; never change it.
-- version 1
CREATE TABLE threads (
  name       TEXT PRIMARY KEY,
  cwd        TEXT,
  keep_open  TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE entries (
  id           INTEGER PRIMARY KEY,
  thread       TEXT NOT NULL REFERENCES threads(name),
  kind         TEXT NOT NULL,
  title        TEXT NOT NULL,
  body         TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL CHECK (status IN ('none','open','resolved','closed')),
  author       TEXT NOT NULL,
  reply_to     INTEGER REFERENCES entries(id),
  created_at   TEXT NOT NULL,
  resolved_at  TEXT,
  resolve_note TEXT
);
CREATE INDEX entries_thread ON entries(thread, id);
CREATE INDEX entries_open   ON entries(status) WHERE status = 'open';

CREATE TABLE events (
  id     INTEGER PRIMARY KEY,
  at     TEXT NOT NULL,
  actor  TEXT NOT NULL,
  target TEXT NOT NULL,
  action TEXT NOT NULL,
  data   TEXT NOT NULL
);
-- version 2
CREATE TABLE todos (
  id          INTEGER PRIMARY KEY,
  title       TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'open'
              CHECK (status IN ('open','done','cancelled','merged')),
  added_on    TEXT NOT NULL,
  closed_on   TEXT,
  close_note  TEXT,
  merged_into INTEGER REFERENCES todos(id),
  owner       TEXT,
  waiting     TEXT,
  next        TEXT,
  place       TEXT,
  thread      TEXT REFERENCES threads(name),
  refs        TEXT,
  body        TEXT,
  updated_at  TEXT NOT NULL
);
CREATE INDEX todos_open ON todos(status) WHERE status = 'open';
-- version 3
CREATE TABLE series (
  name    TEXT PRIMARY KEY,
  dir     TEXT NOT NULL,
  todo_id INTEGER REFERENCES todos(id),
  repo    TEXT
);

CREATE TABLE tickets (
  id         INTEGER PRIMARY KEY,
  series     TEXT NOT NULL REFERENCES series(name),
  key        TEXT NOT NULL,
  title      TEXT NOT NULL,
  path       TEXT NOT NULL,
  body_hash  TEXT NOT NULL,
  status     TEXT NOT NULL DEFAULT 'draft'
             CHECK (status IN ('draft','ready','doing','review','done','cancelled')),
  thread     TEXT REFERENCES threads(name),
  issue      TEXT,
  refs       TEXT,
  updated_at TEXT NOT NULL,
  UNIQUE (series, key)
);

CREATE TABLE ticket_deps (
  ticket  INTEGER NOT NULL REFERENCES tickets(id),
  blocker INTEGER NOT NULL REFERENCES tickets(id),
  PRIMARY KEY (ticket, blocker)
);
CREATE INDEX ticket_deps_blocker ON ticket_deps(blocker);

CREATE TABLE ticket_gates (
  id     INTEGER PRIMARY KEY,
  ticket INTEGER NOT NULL REFERENCES tickets(id),
  kind   TEXT NOT NULL CHECK (kind IN ('pr','approval','date','other')),
  text   TEXT NOT NULL,
  ref    TEXT,
  met_at TEXT
);
CREATE INDEX ticket_gates_ticket ON ticket_gates(ticket);
-- version 4
ALTER TABLE todos ADD COLUMN labels TEXT;
