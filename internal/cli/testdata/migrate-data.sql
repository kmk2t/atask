-- A 0.x (version 4) database for the migrate tests: todos in the four
-- statuses with every column used, entries in the four statuses (one with
-- reply_to, one of a kind that has no preset), a keep-open mark, and tickets
-- with a dependency and gates.
INSERT INTO threads (name, cwd, keep_open, created_at) VALUES
  ('web__login',  '~/work/web/login',  NULL, '2026-01-10T09:00:00+09:00'),
  ('api__search', '~/work/api/search', 'dev server を動かしている', '2026-01-11T09:00:00+09:00'),
  ('docs__guide', NULL, NULL, '2026-01-05T09:00:00+09:00');

INSERT INTO entries (id, thread, kind, title, body, status, author, reply_to, created_at, resolved_at, resolve_note) VALUES
  (1, 'web__login',  'start',    'Login form',      '',               'none',     'worker', NULL, '2026-01-10T09:00:00+09:00', NULL, NULL),
  (2, 'web__login',  'question', 'Password reset?', 'Do we need it?', 'resolved', 'worker', NULL, '2026-01-10T09:30:00+09:00', '2026-01-10T10:00:00+09:00', 'No.'),
  (3, 'web__login',  'decision', 'no reset',        'as answered',    'none',     'worker', 2,    '2026-01-10T10:05:00+09:00', NULL, NULL),
  (4, 'web__login',  'request',  'PR 作成',         '- ブランチ: feature/login', 'closed', 'worker', NULL, '2026-01-10T11:00:00+09:00', '2026-01-10T11:10:00+09:00', '承認: PR 作成'),
  (5, 'web__login',  'done',     'Login form done', '- PR: #7',       'open',     'worker', NULL, '2026-01-10T12:00:00+09:00', NULL, NULL),
  (6, 'api__search', 'request',  'PR 作成',         '',               'open',     'worker', NULL, '2026-01-11T10:00:00+09:00', NULL, NULL),
  (7, 'api__search', 'wait',     'CI を待つ',       '',               'open',     'worker', NULL, '2026-01-11T10:30:00+09:00', NULL, NULL),
  (8, 'api__search', 'decision', 'use fts',         '',               'closed',   'worker', NULL, '2026-01-11T11:00:00+09:00', '2026-01-11T11:30:00+09:00', NULL);

INSERT INTO todos (id, title, status, added_on, closed_on, close_note, merged_into, owner, waiting, next, place, thread, refs, body, labels, updated_at) VALUES
  (1,  'Write the guide', 'open', '2026-01-05', NULL, NULL, NULL, 'さくら', NULL, 'outline', 'task/2026-01-05/guide/', 'docs__guide',
       'PR me/x#1' || char(10) || '会話 ID: abc', 'first draft', 'docs' || char(10) || 'urgent', '2026-01-06T12:00:00+09:00'),
  (2,  'Pick a name', 'open', '2026-01-05', NULL, NULL, NULL, 'さくら', 'レビューの返事', NULL, NULL, NULL, NULL, NULL, NULL, '2026-01-06T13:00:00+09:00'),
  (3,  'Ship the login form', 'done', '2026-01-06', '2026-01-07', 'shipped', NULL, 'session:web/login', NULL, NULL, NULL, 'web__login', NULL, NULL, NULL, '2026-01-07T15:00:00+09:00'),
  (4,  'Old idea', 'cancelled', '2026-01-06', '2026-01-08', 'not needed', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'was a thought', NULL, '2026-01-08T09:00:00+09:00'),
  (5,  'Guide outline', 'merged', '2026-01-06', '2026-01-08', NULL, 1, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'docs', '2026-01-08T10:00:00+09:00'),
  (12, 'Review the login PR', 'open', '2026-01-10', NULL, NULL, NULL, '管理', NULL, NULL, NULL, 'web__login', NULL, NULL, NULL, '2026-01-10T12:30:00+09:00');

INSERT INTO series (name, dir, todo_id, repo) VALUES ('atask core', 'notes/2026-01-01-atask/tickets/', 1, 'me/atask');

INSERT INTO tickets (id, series, key, title, path, body_hash, status, thread, issue, refs, updated_at) VALUES
  (1, 'atask core', 'T1', 'Store', 'T1-store.md', 'h1', 'done',      NULL, NULL, NULL, '2026-01-02T10:00:00+09:00'),
  (2, 'atask core', 'T2', 'CLI',   'T2-cli.md',   'h2', 'ready',     NULL, NULL, NULL, '2026-01-02T11:00:00+09:00'),
  (3, 'atask core', 'T3', 'UI',    'T3-ui.md',    'h3', 'review',    NULL, NULL, NULL, '2026-01-03T11:00:00+09:00'),
  (4, 'atask core', 'T4', 'Sync',  'T4-sync.md',  'h4', 'cancelled', NULL, NULL, NULL, '2026-01-03T12:00:00+09:00'),
  (5, 'atask core', 'T5', 'Docs',  'T5-docs.md',  'h5', 'doing',     'docs__guide', 'me/atask#9', 'PR me/atask#10', '2026-01-05T10:00:00+09:00');

INSERT INTO ticket_deps (ticket, blocker) VALUES (2, 1), (5, 1), (5, 2);

INSERT INTO ticket_gates (ticket, kind, text, ref, met_at) VALUES
  (2, 'pr',       'PR #3 がマージされている', 'me/atask#3', NULL),
  (2, 'approval', 'ユーザーの了承',           NULL,            '2026-01-02T12:00:00+09:00');

INSERT INTO events (at, actor, target, action, data) VALUES ('2026-01-10T09:00:00+09:00', 'worker', 'entry:1', 'post', '{}');
