CREATE TABLE items (
  id         INTEGER PRIMARY KEY,
  title      TEXT NOT NULL,
  body       TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status <> ''),  -- built in or from [status] of config.toml
  assignee   TEXT NOT NULL DEFAULT '',
  priority   INTEGER NOT NULL DEFAULT 0 CHECK (priority >= 0),   -- 0: none
  labels     TEXT NOT NULL DEFAULT '',      -- sorted, unique, one per line
  thread     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,                 -- local time, ISO 8601
  updated_at TEXT NOT NULL,
  closed_at  TEXT,
  report     TEXT NOT NULL DEFAULT ''       -- what was done, in words that can go outside
);
CREATE INDEX items_active ON items(status) WHERE status IN ('open','waiting','review');
CREATE INDEX items_thread ON items(thread, id) WHERE thread <> '';

CREATE TABLE comments (
  id         INTEGER PRIMARY KEY,
  item_id    INTEGER NOT NULL REFERENCES items(id),
  author     TEXT NOT NULL,                 -- role (manager / worker …)
  body       TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX comments_item ON comments(item_id, id);

CREATE TABLE label_names (
  name       TEXT PRIMARY KEY,
  grp        TEXT NOT NULL,
  desc       TEXT NOT NULL,
  created_by TEXT NOT NULL,
  created_at TEXT NOT NULL
);
