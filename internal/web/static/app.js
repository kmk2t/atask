if (new URLSearchParams(location.search).has('t')) {
  history.replaceState(null, '', location.pathname + location.hash);
}

const token = document.querySelector('meta[name="atask-token"]').content;
const interval = Number(document.querySelector('meta[name="atask-interval"]').content) || 2000;
// The screen when the address names none: board when [assignees] has a person.
const defaultView = document.querySelector('meta[name="atask-view"]')?.content === 'board' ? 'board' : 'list';
const VIEWS = ['board', 'list'];
// A board group shows this many items, then a link to the rest in the list.
const GROUP_LIMIT = 8;

const NONE = '\u0000';
const ref = (id) => 'atask-' + id;
const FILTERS = ['status', 'assignee', 'label', 'thread', 'q'];

const $ = (sel) => document.querySelector(sel);
const filters = $('#filters');
const tbody = $('#items tbody');

let version = null;
let selected = null;
let view = defaultView;
let statuses = [];
let labelInfo = new Map();

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === 'class') e.className = v;
    else if (k === 'text') e.textContent = v;
    else e.setAttribute(k, v);
  }
  for (const c of children) {
    if (c != null) e.append(c);
  }
  return e;
}

async function api(path, body) {
  const opt = body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Atask-Token': token },
    body: JSON.stringify(body),
  };
  const res = await fetch(path, opt);
  const data = await res.json().catch(() => ({ error: `${res.status} ${res.statusText}` }));
  if (!res.ok) {
    const err = new Error(data.error || res.statusText);
    err.hint = data.hint;
    throw err;
  }
  return data;
}

function readHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  const state = {};
  for (const k of FILTERS) state[k] = p.get(k) ?? '';
  state.item = Number(p.get('item')) || null;
  // #view= says the screen; a bookmark with only filters (#assignee=user)
  // opens the list as it always did.
  const v = p.get('view');
  state.view = VIEWS.includes(v) ? v : FILTERS.some((k) => state[k]) ? 'list' : defaultView;
  return state;
}

function hashOf(state) {
  const p = new URLSearchParams();
  p.set('view', state.view);
  if (state.view === 'list') for (const k of FILTERS) if (state[k]) p.set(k, state[k]);
  if (state.item) p.set('item', state.item);
  return '#' + p.toString();
}

function writeHash(state) {
  const hash = hashOf(state);
  if (hash !== location.hash) history.replaceState(null, '', hash);
}

function currentState() {
  const state = { item: selected, view };
  for (const k of FILTERS) state[k] = filters.elements[k].value;
  if (state.status === 'unfinished') state.status = '';
  return state;
}

function itemHref(id) {
  return hashOf({ ...currentState(), item: id });
}

function fillSelect(select, values, keep) {
  const first = select.options[0];
  select.replaceChildren(first);
  if (select.name !== 'label') select.append(el('option', { value: NONE, text: '(none)' }));
  for (const v of values) {
    const props = { value: v, text: v };
    if (select.name === 'label' && labelInfo.has(v)) props.title = labelTitle(labelInfo.get(v));
    select.append(el('option', props));
  }
  if (keep && ![...select.options].some((o) => o.value === keep)) {
    select.append(el('option', { value: keep, text: keep }));
  }
  select.value = keep || '';
}

const NOT_IN_CONFIG = 'not in config';
const notInConfigText = 'Not in config.toml any more: set these items to another status.';

function fillStatusFilter(want) {
  const select = filters.elements.status;
  for (const o of [...select.options]) if (o.dataset.meta) o.remove();
  const closed = select.querySelector('option[data-more-statuses-before]');
  const has = (v) => [...select.options].some((o) => o.value === v);
  for (const s of statuses) {
    const fixed = [...select.options].find((o) => o.value === s.name);
    if (fixed) {
      fixed.title = s.desc;
      continue;
    }
    const gone = s.kind === NOT_IN_CONFIG;
    select.insertBefore(el('option', {
      value: s.name, text: gone ? `${s.name} (not in config)` : s.name,
      title: gone ? notInConfigText : s.desc, 'data-meta': '1',
    }), closed);
  }
  if (want && !has(want)) {
    select.insertBefore(el('option', {
      value: want, text: want.includes(',') ? want : `${want} (not in config)`, 'data-meta': '1',
    }), closed);
  }
  select.value = want || 'unfinished';
}

function fillLegend() {
  $('#status-legend').replaceChildren(...statuses.flatMap((s) => [
    el('dt', { text: s.name }),
    el('dd', {
      text: s.kind === NOT_IN_CONFIG ? notInConfigText
        : s.kind === 'parked' ? `${s.desc} (put aside: not in the unfinished list)` : s.desc,
    }),
  ]));
}

const REFUSED = new Set(['deny', 'not allowed']);

function labelTitle(l) {
  if (l.kind === 'deny') return `Refused: ${l.hint}`;
  if (l.kind === 'not allowed') return 'Not in [labels] of config.toml: take it off, or add it there' + (l.hint ? ` (${l.hint})` : '');
  return l.by ? `${l.desc} (by ${l.by})` : l.desc;
}

function labelTerms(list) {
  return list.flatMap((l) => [
    el('dt', { text: l.name }),
    el('dd', {}, l.desc || labelTitle(l), l.by ? el('span', { class: 'by', text: ` (by ${l.by})` }) : null),
  ]);
}

function fillLabelLegend(meta) {
  const info = meta.label_info;
  const of = (kinds) => info.filter((l) => kinds.includes(l.kind));
  const parts = [];
  const section = (title, list, desc) => {
    if (!list.length && !desc) return;
    parts.push(el('p', { class: 'legend-group' }, el('strong', { text: title }), desc ? ': ' : null, desc));
    if (list.length) parts.push(el('dl', { class: 'fields' }, ...labelTerms(list)));
  };
  if (!meta.labels_listed) {
    parts.push(el('p', { class: 'legend-group', text: 'config.toml has no [labels]: any label may be used.' }));
  }
  section('Labels one by one', of(['names']));
  for (const g of meta.label_groups) {
    const desc = el('span', {}, g.desc, g.by ? el('span', { class: 'by', text: ` (by ${g.by})` }) : null);
    section(`Group ${g.name}`, info.filter((l) => l.kind === 'group' && l.group === g.name), desc);
  }
  section('Labels atask uses', of(['post', 'guard', 'keep']));
  section('Refused', of(['deny']).map((l) => ({ ...l, desc: l.hint })));
  $('#label-legend').replaceChildren(...parts);
}

function fillLabelOptions() {
  $('#label-options').replaceChildren(...[...labelInfo.values()]
    .filter((l) => !REFUSED.has(l.kind))
    .map((l) => el('option', { value: l.name, label: labelTitle(l) })));
}

async function loadMeta() {
  const meta = await api('/api/meta');
  $('#actor').textContent = meta.actor;
  statuses = meta.statuses;
  labelInfo = new Map(meta.label_info.map((l) => [l.name, l]));
  const state = readHash();
  fillStatusFilter(state.status);
  fillLegend();
  fillLabelLegend(meta);
  fillLabelOptions();
  fillSelect(filters.elements.assignee, meta.assignees, state.assignee);
  fillSelect(filters.elements.label, meta.labels, state.label);
  fillSelect(filters.elements.thread, meta.threads, state.thread);
  const st = $('#status-select');
  st.replaceChildren(...statuses.filter((s) => s.kind !== NOT_IN_CONFIG)
    .map((s) => el('option', { value: s.name, text: s.name, title: s.desc })));
}

function setStatusSelect(status) {
  const st = $('#status-select');
  st.querySelector('option[data-gone]')?.remove();
  if (![...st.options].some((o) => o.value === status)) {
    st.append(el('option', { value: status, text: `${status} (not in config)`, disabled: '', 'data-gone': '1' }));
  }
  st.value = status;
}

function shortTime(t) {
  return t ? t.slice(5, 16).replace('T', ' ') : '';
}

async function loadList() {
  const state = currentState();
  const p = new URLSearchParams();
  if (state.status) p.set('status', state.status);
  if (state.q) p.set('q', state.q);
  if (state.label) p.set('label', state.label);
  for (const k of ['assignee', 'thread']) {
    if (state[k] === NONE) p.set(k, '');
    else if (state[k]) p.set(k, state[k]);
  }
  const data = await api('/api/items?' + p.toString());
  const rows = data.items.map((it) => {
    const tr = el('tr', { 'data-id': it.id, class: 'st-' + it.status },
      el('td', { class: 'num', text: ref(it.id) }),
      el('td', { class: 'num', text: it.priority ? 'P' + it.priority : '' }),
      el('td', {}, el('span', { class: 'badge st-' + it.status, text: it.status })),
      el('td', { class: 'title' },
        el('a', { href: itemHref(it.id), title: it.title, text: it.title }),
        ...it.labels.map((l) => el('span', { class: 'label', text: l }))),
      el('td', { class: 'who' }, el('span', { class: 'cut', title: it.assignee, text: it.assignee })),
      el('td', { class: 'thread' }, el('span', { class: 'cut', title: it.thread, text: it.thread })),
      el('td', { class: 'time', title: it.updated_at, text: shortTime(it.updated_at) }));
    if (it.id === selected) tr.setAttribute('aria-current', 'true');
    return tr;
  });
  tbody.replaceChildren(...rows);
  $('#count').textContent = data.total > data.items.length
    ? `Items: ${data.items.length} of ${data.total} (narrow the filters to see the rest)`
    : `Items: ${data.total}`;
}

function cardItem(it) {
  const link = el('a', { href: itemHref(it.id), 'data-id': it.id },
    el('span', { class: 'num', text: ref(it.id) }),
    it.priority ? el('span', { class: 'num', text: 'P' + it.priority }) : null,
    it.status !== 'open' ? el('span', { class: 'badge st-' + it.status, text: it.status }) : null,
    el('span', { class: 'card-title', title: it.title, text: it.title }));
  if (it.id === selected) link.setAttribute('aria-current', 'true');
  const meta = it.labels.map((l) => el('span', { class: 'label', text: l }));
  if (it.thread) meta.push(el('span', { class: 'thread', text: it.thread }));
  return el('li', {}, link, meta.length ? el('p', { class: 'card-meta' }, ...meta) : null);
}

// The list statuses that show the same items as a board section.
const SECTION_STATUS = { people: '', answers: 'waiting,review', progress: 'open' };

function groupBlock(section, g) {
  const name = el('span', { class: 'who-name' }, g.assignee || '(nobody)',
    g.person ? el('span', { class: 'kind person', text: 'person' }) : null,
    g.assignee && !g.allowed ? el('span', { class: 'kind stray', title: 'Not allowed by [assignees] in config.toml', text: 'not in [assignees]' }) : null);
  const shown = g.items.slice(0, GROUP_LIMIT);
  const parts = [
    el('h4', { class: 'who' }, name, el('span', { class: 'n', text: String(g.items.length) })),
    el('ul', { class: 'cards' }, ...shown.map(cardItem)),
  ];
  const rest = g.items.length - shown.length;
  if (rest > 0) {
    const href = hashOf({ view: 'list', status: SECTION_STATUS[section.key] ?? '', assignee: g.assignee || NONE });
    parts.push(el('p', { class: 'more' }, el('a', { href, text: `${rest} more` }),
      ` of ${g.assignee || 'nobody'} in the list`));
  }
  return parts;
}

async function loadBoard() {
  const data = await api('/api/board');
  const lanes = data.sections.map((s) => {
    const body = [];
    if (s.key === 'people' && !data.people.length) {
      body.push(el('p', { class: 'empty', text: 'No person in [assignees]: give a name kind = "person" in config.toml to see the items that wait for people here.' }));
    } else if (!s.groups.length) {
      body.push(el('p', { class: 'empty', text: 'Nothing.' }));
    }
    for (const g of s.groups) body.push(...groupBlock(s, g));
    return el('section', { class: 'lane lane-' + s.key, 'aria-labelledby': 'lane-' + s.key },
      el('h3', { id: 'lane-' + s.key }, s.title, ' ', el('span', { class: 'n', text: String(s.count) })),
      el('p', { class: 'lane-desc', text: s.desc }),
      ...body);
  });
  const nobody = el('details', { class: 'lane lane-unassigned', id: 'not-assigned' },
    el('summary', {}, 'Not assigned ', el('span', { class: 'n', text: String(data.not_assigned.length) }),
      el('span', { class: 'lane-desc', text: ' open items nobody has taken yet' })),
    data.not_assigned.length ? el('ul', { class: 'cards' }, ...data.not_assigned.map(cardItem))
      : el('p', { class: 'empty', text: 'Nothing.' }));
  if (document.getElementById('not-assigned')?.open) nobody.open = true;
  lanes.push(nobody);
  if (data.parked.length) {
    lanes.push(el('p', { class: 'lane-desc parked' }, 'Put aside: ',
      ...data.parked.flatMap((p, i) => [i ? ', ' : null,
        el('a', { href: hashOf({ view: 'list', status: p.status }), text: `${p.status} ${p.count}` })])));
  }
  $('#board-legend').replaceChildren(...data.sections.flatMap((s) => [el('dt', { text: s.title }), el('dd', { text: s.desc })]),
    el('dt', { text: 'Not assigned' }), el('dd', { text: 'Open items nobody has taken yet.' }),
    el('dt', { text: 'Put aside' }), el('dd', { text: 'Items in a parked status, counted; the link opens them in the list.' }));
  $('#board-lanes').replaceChildren(...lanes);
}

function setView(v) {
  view = v;
  const board = v === 'board';
  $('#board').hidden = !board;
  $('#list').hidden = board;
  filters.hidden = board;
  for (const [id, on] of [['#view-board', board], ['#view-list', !board]]) {
    if (on) $(id).setAttribute('aria-current', 'page');
    else $(id).removeAttribute('aria-current');
  }
  $('#view-board').href = hashOf({ view: 'board', item: selected });
  $('#view-list').href = hashOf({ ...currentState(), view: 'list' });
}

function loadView() {
  return view === 'board' ? loadBoard() : loadList();
}

function field(dl, name, value) {
  if (!value && value !== 0) return;
  dl.append(el('dt', { text: name }), el('dd', { text: String(value) }));
}

// linkify returns the text as text nodes, with http(s) URLs as links. Nothing
// is parsed as HTML.
function linkify(text) {
  const out = [];
  let last = 0;
  for (const m of text.matchAll(/https?:\/\/[^\s<>"']+/g)) {
    const url = m[0].replace(/[.,;:!?)\]]+$/, '');
    out.push(text.slice(last, m.index), el('a', { href: url, rel: 'noopener noreferrer', target: '_blank', text: url }));
    last = m.index + url.length;
  }
  out.push(text.slice(last));
  return out;
}

function reportSection(report) {
  const heading = el('div', { class: 'report-heading' }, el('h3', { id: 'report-heading', text: 'Report' }));
  if (!report) return [heading, el('p', { class: 'empty', text: 'No report yet.' })];
  heading.append(el('span', { class: 'copy' },
    el('button', { type: 'button', class: 'copy-button', command: '--copy', commandfor: 'report-text', 'aria-label': 'Copy the report' },
      'Copy'),
    el('span', { class: 'tip', role: 'status' })));
  const text = el('div', { id: 'report-text', class: 'text report', 'aria-labelledby': 'report-heading' }, ...linkify(report));
  return [heading, text];
}

const copyTimers = new WeakMap();

function copyFeedback(button, message, failed) {
  const tip = button.nextElementSibling;
  clearTimeout(copyTimers.get(button));
  button.removeAttribute('data-copied');
  button.removeAttribute('data-failed');
  tip.textContent = '';
  button.setAttribute(failed ? 'data-failed' : 'data-copied', '');
  requestAnimationFrame(() => (tip.textContent = message));
  copyTimers.set(button, setTimeout(() => {
    button.removeAttribute('data-copied');
    button.removeAttribute('data-failed');
    tip.textContent = '';
  }, 4000));
}

// copyReport writes the report to the clipboard. Over plain http (--lan) the
// Clipboard API is not there, so the text is selected for the system's copy.
async function copyReport(button, target) {
  const text = target.innerText.trim();
  if (!text) return;
  if (window.isSecureContext && navigator.clipboard) {
    try {
      await navigator.clipboard.writeText(text);
      copyFeedback(button, 'Copied');
      return;
    } catch {
      // fall through to selecting the text
    }
  }
  const range = document.createRange();
  range.selectNodeContents(target);
  const sel = getSelection();
  sel.removeAllRanges();
  sel.addRange(range);
  copyFeedback(button, 'Selected: copy it from the menu', true);
}

if ('command' in HTMLButtonElement.prototype) {
  document.addEventListener('command', (e) => {
    if (e.command === '--copy') copyReport(e.source, e.target);
  }, true);
} else {
  document.addEventListener('click', (e) => {
    const button = e.target.closest?.('button[command="--copy"]');
    if (button) copyReport(button, document.getElementById(button.getAttribute('commandfor')));
  });
}

async function loadDetail() {
  const detail = $('#detail');
  if (!selected) {
    detail.hidden = true;
    $('#empty-detail').hidden = false;
    return;
  }
  let it;
  try {
    it = await api('/api/items/' + selected);
  } catch (e) {
    detail.hidden = false;
    $('#empty-detail').hidden = true;
    $('#view').replaceChildren(el('p', { class: 'error', role: 'alert', text: e.message }));
    $('.actions').hidden = true;
    return;
  }
  const dl = el('dl', { class: 'fields' });
  field(dl, 'status', it.status);
  field(dl, 'priority', it.priority || '');
  field(dl, 'assignee', it.assignee);
  field(dl, 'labels', it.labels.join(', '));
  field(dl, 'thread', it.thread);
  field(dl, 'created', it.created_at);
  field(dl, 'updated', it.updated_at);
  field(dl, 'closed', it.closed_at || '');
  const comments = it.comments.map((c) => el('article', { class: 'comment' },
    el('p', { class: 'meta' }, el('strong', { text: c.author || '(unknown)' }), ' · ', el('time', { text: c.created_at })),
    el('div', { class: 'text', text: c.body })));
  $('#view').replaceChildren(
    el('h2', { id: 'detail-heading' }, el('span', { class: 'num', text: ref(it.id) + ' ' }), it.title),
    dl,
    it.body ? el('div', { class: 'text body', text: it.body }) : el('p', { class: 'empty', text: 'No description.' }),
    ...reportSection(it.report),
    el('h3', { text: `Comments (${it.comments.length})` }),
    ...comments);
  $('.actions').hidden = false;
  $('#item-label-options').replaceChildren(...it.labels.map((l) => el('option', { value: l })));
  setStatusSelect(it.status);
  const prio = $('#priority-input');
  if (document.activeElement !== prio) prio.value = it.priority;
  $('#done-form button').disabled = it.status === 'done';
  detail.hidden = false;
  $('#empty-detail').hidden = true;
}

async function refresh() {
  try {
    await Promise.all([loadView(), loadDetail()]);
    $('#live').textContent = '';
  } catch (e) {
    $('#live').textContent = 'Could not load: ' + e.message;
  }
}

const narrow = matchMedia('(width < 900px)');

function setBackHref() {
  const back = $('#back');
  back.href = hashOf({ ...currentState(), item: null });
  back.textContent = view === 'board' ? '← Board' : '← Items';
  setView(view);
}

function select(id) {
  const prev = selected;
  selected = id;
  writeHash(currentState());
  setBackHref();
  for (const e of document.querySelectorAll('#items tbody tr, #board-lanes a[data-id]')) {
    if (Number(e.dataset.id) === id) e.setAttribute('aria-current', 'true');
    else e.removeAttribute('aria-current');
  }
  $('#result').textContent = '';
  loadDetail().then(() => {
    if (!narrow.matches) return;
    if (id) window.scrollTo(0, 0);
    else if (prev) {
      const rows = view === 'board' ? '#board-lanes a' : '#items tbody tr';
      document.querySelector(`${rows}[data-id="${prev}"]`)?.scrollIntoView({ block: 'center' });
    }
  });
}

async function act(form, path, body, done) {
  const button = form.querySelector('button[type="submit"]');
  const result = $('#result');
  button.disabled = true;
  result.className = 'result';
  try {
    const r = await api(`/api/items/${selected}/${path}`, body);
    result.textContent = r.changed ? done : 'Nothing changed.';
    form.reset();
    await refresh();
  } catch (e) {
    result.className = 'result error';
    result.textContent = e.message + (!e.hint ? '' : e.hint.includes('\n') ? `\n${e.hint}` : ` (${e.hint})`);
    result.scrollIntoView({ block: 'nearest' });
  } finally {
    button.disabled = false;
  }
}

$('#done-form').addEventListener('submit', (e) => {
  e.preventDefault();
  act(e.target, 'done', { note: e.target.elements.note.value }, `${ref(selected)} is done.`);
});
$('#comment-form').addEventListener('submit', (e) => {
  e.preventDefault();
  act(e.target, 'comment', { body: e.target.elements.body.value }, 'Comment added.');
});
$('#report-form').addEventListener('submit', (e) => {
  e.preventDefault();
  act(e.target, 'report', { body: e.target.elements.body.value }, 'Added to the report.');
});
$('#status-form').addEventListener('submit', (e) => {
  e.preventDefault();
  const status = e.target.elements.status.value;
  act(e.target, 'status', { status }, `Status set to ${status}.`);
});
$('#priority-form').addEventListener('submit', (e) => {
  e.preventDefault();
  const priority = Number(e.target.elements.priority.value);
  act(e.target, 'priority', { priority }, priority ? `Priority set to ${priority}.` : 'Priority removed.');
});
$('#labels-form').addEventListener('submit', (e) => {
  e.preventDefault();
  const { add, remove } = e.target.elements;
  act(e.target, 'labels', { add: [add.value], remove: [remove.value] }, 'Labels changed.');
});
for (const name of ['comment', 'report']) {
  $('#' + name + '-body').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      $('#' + name + '-form').requestSubmit();
    }
  });
}

let searchTimer;
filters.addEventListener('input', (e) => {
  clearTimeout(searchTimer);
  const wait = e.target.name === 'q' ? 250 : 0;
  searchTimer = setTimeout(() => {
    writeHash(currentState());
    setBackHref();
    loadList().catch((err) => { $('#live').textContent = 'Could not load: ' + err.message; });
  }, wait);
});
filters.addEventListener('submit', (e) => e.preventDefault());

tbody.addEventListener('click', (e) => {
  const tr = e.target.closest('tr');
  if (!tr) return;
  e.preventDefault();
  select(Number(tr.dataset.id));
});

function applyFilters(state) {
  fillStatusFilter(state.status);
  for (const k of ['assignee', 'label', 'thread']) {
    const select = filters.elements[k];
    if (state[k] && ![...select.options].some((o) => o.value === state[k])) {
      select.append(el('option', { value: state[k], text: state[k] }));
    }
    select.value = state[k];
  }
  filters.elements.q.value = state.q;
}

window.addEventListener('hashchange', () => {
  const state = readHash();
  const filtersChanged = state.view === 'list' && FILTERS.some((k) => (currentState()[k] || '') !== state[k]);
  if (state.view !== view || filtersChanged) {
    if (state.view === 'list') applyFilters(state);
    setView(state.view);
    setBackHref();
    loadView().catch((err) => { $('#live').textContent = 'Could not load: ' + err.message; });
  }
  if (state.item !== selected) select(state.item);
});

async function poll() {
  if (!document.hidden) {
    try {
      const { version: v } = await api('/api/version');
      if (version !== null && v !== version) {
        await loadMeta();
        await refresh();
      }
      version = v;
    } catch (e) {
      $('#live').textContent = 'atask web is not answering (stopped?)';
    }
  }
  setTimeout(poll, interval);
}

async function start() {
  const state = readHash();
  filters.elements.status.value = state.status || 'unfinished';
  if (!filters.elements.status.value) filters.elements.status.value = 'unfinished';
  filters.elements.q.value = state.q;
  selected = state.item;
  setView(state.view);
  try {
    await loadMeta();
  } catch (e) {
    $('#live').textContent = 'Could not load: ' + e.message;
  }
  setBackHref();
  await refresh();
  poll();
}

start();
