import { api } from './api.js';
import { el, card, statusPill, who, isPerson, actorName, postKind, day } from './dom.js';

const $ = (sel) => document.querySelector(sel);

const GROUP_LIMIT = 50;
const STATUS_ORDER = ['waiting', 'review', 'open'];

const filters = () => $('#filters');
const opened = new Map();
const expanded = new Set();
let statuses = [];

function statusRank(s) {
  const i = STATUS_ORDER.indexOf(s);
  if (i >= 0) return i;
  const j = statuses.findIndex((x) => x.name === s && x.kind === 'parked');
  return j >= 0 ? 10 + j : 100;
}

function byTurn(a, b) {
  return statusRank(a.status) - statusRank(b.status)
    || (a.priority || Infinity) - (b.priority || Infinity)
    || (a.updated_at < b.updated_at ? 1 : a.updated_at > b.updated_at ? -1 : 0);
}

function quote(s) {
  return /^[\w.,:/@+-]+$/.test(s) ? s : `'${s.replaceAll("'", "'\\''")}'`;
}

function cli(ctx, s) {
  const parts = ['atask ls'];
  const st = statusParam(ctx, s);
  if (st === 'all') parts.push('--all');
  else if (st === 'closed') parts.push('--closed');
  else if (st !== 'unfinished') parts.push('-s ' + quote(st));
  if (s.assignee != null) parts.push('-a ' + quote(s.assignee));
  if (s.label) parts.push('-l ' + quote(s.label));
  if (s.thread != null) parts.push('--thread ' + quote(s.thread));
  if (s.q) parts.push('--grep ' + quote(s.q));
  if (s.since) parts.push('--since ' + quote(s.since));
  return parts.join(' ');
}

function statusParam(ctx, s) {
  if (s.status) return s.status;
  if (s.closed_since) return 'closed';
  if (s.aside) return ['open', 'waiting', 'review', ...ctx.parkedStatuses()].join(',');
  return 'unfinished';
}

function query(ctx, s) {
  const p = new URLSearchParams({ limit: '2000', status: statusParam(ctx, s) });
  for (const k of ['assignee', 'thread']) if (s[k] != null) p.set(k, s[k]);
  for (const k of ['label', 'q', 'since', 'closed_since']) if (s[k]) p.set(k, s[k]);
  return '/api/items?' + p.toString();
}

function groupsOf(ctx, list, by) {
  if (by === 'who') {
    const names = [...new Set(list.map((it) => it.assignee))];
    const rank = (n) => (n === actorName() && isPerson(n) ? 0 : isPerson(n) ? 1 : n ? 2 : 3);
    names.sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
    return names.map((n) => ({
      key: 'who:' + n, head: who(n, { nobody: '(nobody)' }), fold: !n,
      desc: !n ? 'Nobody has taken these yet.' : isPerson(n) ? 'A person.' : '',
      items: list.filter((it) => it.assignee === n),
    }));
  }
  const group = ctx.meta.label_groups.find((g) => g.name === by);
  if (group) {
    const labels = ctx.meta.label_info.filter((l) => l.kind === 'group' && l.group === by);
    const out = labels.map((l) => ({
      key: 'label:' + l.name, head: el('span', { class: 'gh', text: l.name }), desc: l.desc,
      items: list.filter((it) => it.labels.includes(l.name)),
    })).filter((g) => g.items.length);
    const yours = (g) => g.items.filter((it) => isPerson(it.assignee)).length;
    const newest = (g) => g.items.reduce((m, it) => (it.updated_at > m ? it.updated_at : m), '');
    out.sort((a, b) => yours(b) - yours(a) || (newest(a) < newest(b) ? 1 : newest(a) > newest(b) ? -1 : 0));
    const none = list.filter((it) => !labels.some((l) => it.labels.includes(l.name)));
    if (none.length) out.push({ key: 'label:', head: el('span', { class: 'gh', text: `(no ${by} label)` }), fold: true, items: none });
    return out;
  }
  const names = [...new Set(list.map((it) => it.status))].sort((a, b) => statusRank(a) - statusRank(b) || a.localeCompare(b));
  return names.map((s) => {
    const info = statuses.find((x) => x.name === s);
    return {
      key: 'status:' + s, head: statusPill(s), desc: info?.desc || '',
      fold: info?.kind === 'parked', items: list.filter((it) => it.status === s),
    };
  });
}

function groupItems(ctx, g, hide) {
  const all = [...g.items].sort(byTurn);
  const shown = expanded.has(g.key) ? all : all.slice(0, GROUP_LIMIT);
  const rest = all.length - shown.length;
  return [
    shown.map((it) => card(it, { href: ctx.itemHref(it.id), current: it.id === ctx.state.item, hide })),
    rest > 0 ? el('p', { class: 'more' }, el('button', {
      type: 'button', class: 'ghost', text: `Show ${rest} more`,
      onclick: () => { expanded.add(g.key); render(ctx); },
    })) : null,
  ];
}

function sections(ctx, groups, hide, filtered) {
  return groups.map((g) => {
    const open = opened.has(g.key) ? opened.get(g.key) : filtered || !g.fold;
    const d = el('details', { class: 'grp', 'data-key': g.key, open },
      el('summary', {}, g.head, el('span', { class: 'gn', text: String(g.items.length) }),
        g.desc ? el('span', { class: 'gd', text: g.desc }) : null),
      el('div', { class: 'list' }, groupItems(ctx, g, hide)));
    d.addEventListener('toggle', () => opened.set(g.key, d.open));
    return d;
  });
}

function columns(ctx, groups, hide) {
  const cols = el('div', { class: 'cols', tabindex: '0', role: 'group', 'aria-label': 'Columns (left and right arrow keys move)' },
    groups.map((g) => el('section', { class: 'col', 'data-key': g.key, 'aria-label': g.key.split(':').slice(1).join(':') || '(none)' },
      el('h2', { class: 'col-h' }, g.head, el('span', { class: 'gn', text: String(g.items.length) })),
      el('div', { class: 'list' }, groupItems(ctx, g, hide)))));
  const move = (d) => () => cols.scrollBy({ left: d * cols.clientWidth * 0.86 });
  cols.addEventListener('keydown', (e) => {
    if (e.target !== cols) return;
    if (e.key === 'ArrowRight') { e.preventDefault(); move(1)(); }
    if (e.key === 'ArrowLeft') { e.preventDefault(); move(-1)(); }
  });
  return [
    el('div', { class: 'colnav' },
      el('button', { type: 'button', class: 'ghost', 'aria-label': 'Previous column', text: '‹', onclick: move(-1) }),
      el('button', { type: 'button', class: 'ghost', 'aria-label': 'Next column', text: '›', onclick: move(1) })),
    cols,
  ];
}

function chips(ctx, s) {
  const out = [];
  const chip = (text, clear) => out.push(el('button', {
    type: 'button', 'aria-label': `Remove the filter ${text}`, onclick: () => ctx.go(clear),
  }, text, ' ×'));
  if (s.status) chip('status: ' + s.status, { status: null });
  if (s.aside && !s.status) chip('put aside too', { aside: null });
  if (s.assignee != null) chip('assignee: ' + (s.assignee || '(nobody)'), { assignee: null });
  if (s.label) chip('label: ' + s.label, { label: null });
  if (s.thread != null) chip('thread: ' + (s.thread || '(none)'), { thread: null });
  if (s.q) chip('search: ' + s.q, { q: null });
  if (s.since) chip('since ' + s.since, { since: null });
  if (s.closed_since) chip('closed since ' + s.closed_since, { closed_since: null });
  $('#chips').replaceChildren(...out);
}

function layoutOf(s) {
  if (s.layout === 'sections' || s.layout === 'columns') return s.layout;
  return matchMedia('(width < 900px)').matches ? 'sections' : 'columns';
}

function setControls(ctx, s) {
  const by = s.group || 'status';
  for (const b of $('#group-by').querySelectorAll('button')) b.setAttribute('aria-pressed', String(b.dataset.group === by));
  const layout = layoutOf(s);
  for (const b of $('#layout').querySelectorAll('button')) b.setAttribute('aria-pressed', String(b.dataset.layout === layout));
  const f = filters().elements;
  if (document.activeElement !== f.q) f.q.value = s.q || '';
  setStatusFilter(s.status || (s.closed_since ? 'closed' : ''));
  for (const k of ['assignee', 'thread']) setSelect(f[k], s[k] == null ? '' : s[k] === '' ? NONE : s[k]);
  setSelect(f.label, s.label || '');
  f.aside.checked = !!s.aside;
  const command = $('#cli');
  command.hidden = !!s.closed_since;
  command.textContent = command.hidden ? '' : cli(ctx, s);
}

const NONE = '\u0000';

function setSelect(select, value) {
  if (value && ![...select.options].some((o) => o.value === value)) {
    select.append(el('option', { value, text: value }));
  }
  select.value = value;
}

function setStatusFilter(want) {
  const select = filters().elements.status;
  for (const o of [...select.options]) if (o.dataset.meta) o.remove();
  const closed = select.querySelector('option[data-more-statuses-before]');
  for (const s of statuses) {
    const fixed = [...select.options].find((o) => o.value === s.name);
    if (fixed) {
      fixed.title = s.desc;
      continue;
    }
    const gone = s.kind === 'not in config';
    select.insertBefore(el('option', {
      value: s.name, text: gone ? `${s.name} (not in config)` : s.name, title: s.desc, 'data-meta': '1',
    }), closed);
  }
  if (want && ![...select.options].some((o) => o.value === want)) {
    select.insertBefore(el('option', { value: want, text: want, 'data-meta': '1' }), closed);
  }
  select.value = want;
}

function fillSelect(select, values) {
  const first = select.options[0];
  select.replaceChildren(first);
  if (select.name !== 'label') select.append(el('option', { value: NONE, text: '(none)' }));
  for (const v of values) select.append(el('option', { value: v, text: v }));
}

export function setMeta(ctx) {
  const m = ctx.meta;
  statuses = m.statuses;
  const f = filters().elements;
  fillSelect(f.assignee, m.assignees);
  fillSelect(f.label, m.labels);
  fillSelect(f.thread, m.threads);
  const seg = $('#group-by');
  for (const b of seg.querySelectorAll('[data-label-group]')) b.remove();
  for (const g of m.label_groups) {
    seg.append(el('button', { type: 'button', 'data-group': g.name, 'data-label-group': '1', 'aria-pressed': 'false', title: g.desc, text: g.name }));
  }
  setControls(ctx, ctx.state);
}

let finishedReports = false;

async function renderFinished(ctx) {
  const d = $('#finished');
  d.hidden = !!(ctx.state.status || ctx.state.closed_since);
  if (d.hidden || !d.open) return;
  const data = await api('/api/items?' + new URLSearchParams({ status: 'closed', since: day(), limit: '2000' }));
  const list = data.items.filter((it) => finishedReports || !postKind(it));
  $('#finished-n').textContent = String(list.length);
  $('#finished-body').replaceChildren(...(list.length
    ? list.map((it) => card(it, { href: ctx.itemHref(it.id), current: it.id === ctx.state.item }))
    : [el('p', { class: 'empty', text: 'Nothing finished today.' })]));
}

export async function render(ctx) {
  const s = ctx.state;
  setControls(ctx, s);
  chips(ctx, s);
  const main = $('#main');
  const y = main.scrollTop;
  const data = await api(query(ctx, s));
  const by = s.group || 'status';
  const groups = groupsOf(ctx, data.items, by);
  const hide = by === 'status' ? ['status'] : by === 'who' ? ['who'] : [];
  const filtered = !!(s.status || s.closed_since || s.assignee != null || s.label || s.thread != null || s.q);
  $('#items-count').textContent = data.total > data.items.length
    ? `${data.items.length} of ${data.total} (narrow the filters to see the rest)`
    : `${data.total} shown`;
  $('#items-body').replaceChildren(...(groups.length
    ? layoutOf(s) === 'columns' ? columns(ctx, groups, hide) : sections(ctx, groups, hide, filtered)
    : [el('p', { class: 'empty', text: 'Nothing matches. Clear a filter to see more.' })]));
  main.scrollTop = y;
  await renderFinished(ctx);
}

export function mark(id) {
  for (const c of document.querySelectorAll('#items .card[data-id]')) {
    c.classList.toggle('is-current', Number(c.dataset.id) === id);
  }
}

export function restoreFocus(id, opener) {
  const links = [...document.querySelectorAll(`#items a[data-open="${id}"]`)].filter((link) => link.getClientRects().length);
  const group = (link) => link?.closest('[data-key], #finished');
  const key = (link) => group(link)?.dataset.key || group(link)?.id;
  const target = links.includes(opener) ? opener : links.find((link) => key(link) === key(opener)) || links[0];
  (target || $('#main')).focus();
}

export function init(ctx) {
  const f = filters();
  let timer;
  f.addEventListener('input', (e) => {
    clearTimeout(timer);
    const t = e.target;
    timer = setTimeout(() => {
      let value;
      if (t.type === 'checkbox') value = t.checked ? '1' : null;
      else if (t.value === NONE) value = '';
      else value = t.value || null;
      ctx.replace({ [t.name]: value });
    }, t.name === 'q' ? 250 : 0);
  });
  f.addEventListener('submit', (e) => e.preventDefault());
  $('#group-by').addEventListener('click', (e) => {
    const b = e.target.closest('button[data-group]');
    if (b) ctx.go({ group: b.dataset.group === 'status' ? null : b.dataset.group });
  });
  $('#layout').addEventListener('click', (e) => {
    const b = e.target.closest('button[data-layout]');
    if (b) ctx.go({ layout: b.dataset.layout });
  });
  $('#finished').addEventListener('toggle', () => renderFinished(ctx).catch(ctx.report));
  $('#show-reports').addEventListener('change', (e) => {
    finishedReports = e.target.checked;
    renderFinished(ctx).catch(ctx.report);
  });
}
