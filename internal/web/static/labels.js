import { api } from './api.js';
import { el } from './dom.js';

const $ = (sel) => document.querySelector(sel);

const PEOPLE_TITLE = 'Items that wait for a person (open, waiting or review)';

let seq = 0;
let foldOpen = false;

function groupOf(ctx) {
  const names = (ctx.meta?.label_groups || []).map((g) => g.name);
  return names.includes(ctx.state.group) ? ctx.state.group : null;
}

function statusInfo(ctx, name) {
  return (ctx.meta?.statuses || []).find((s) => s.name === name);
}

function unfinishedOf(m, tally) {
  return m.statuses.reduce((n, s) => n + (tally.counts[s] || 0), 0);
}

function peopleBadge(n) {
  return n
    ? el('span', { class: 'yb', title: PEOPLE_TITLE }, el('span', { class: 'visually-hidden', text: 'for people: ' }), String(n))
    : null;
}

function cell(n, cls, href, name) {
  if (!n) {
    return el('td', {}, el('span', { class: 'zero' },
      el('span', { 'aria-hidden': 'true', text: '·' }), el('span', { class: 'visually-hidden', text: '0' })));
  }
  const text = String(n);
  if (!href) return el('td', {}, el('span', { class: 'num', text }));
  return el('td', {}, el('a', {
    class: `cell k${Math.min(n, 5)} ${cls}`, href, 'aria-label': `${name}: ${n}`, text,
  }));
}

function rowOf(ctx, m, r, today) {
  const label = r.label;
  const head = el('th', { scope: 'row', class: 'rn' },
    el('a', { href: ctx.href({ label }), title: r.desc || null, text: label }),
    peopleBadge(r.people));
  return el('tr', {}, head,
    m.statuses.map((s) => cell(r.counts[s], 's-' + (statusInfo(ctx, s)?.kind === 'parked' ? 'parked' : s),
      ctx.href({ label, status: s }), `${label}, ${s}`)),
    cell(r.closed, 's-done', ctx.href({ label, status: 'closed', closed_since: today }), `${label}, closed today`));
}

function plainRow(ctx, m, name, tally, today, links) {
  const head = el('th', { scope: 'row', class: 'rn' }, el('span', { class: 'rn-name', text: name }), peopleBadge(tally.people));
  return el('tr', { class: 'sum-row' }, head,
    m.statuses.map((s) => cell(tally.counts[s], 's-' + (statusInfo(ctx, s)?.kind === 'parked' ? 'parked' : s),
      links ? ctx.href({ status: s }) : null, `${name}, ${s}`)),
    cell(tally.closed, 's-done', links ? ctx.href({ status: 'closed', closed_since: today }) : null, `${name}, closed today`));
}

function tableOf(ctx, m, caption, rows, foot) {
  const firstHead = m.group || 'label';
  const heads = m.statuses.map((s) => el('th', { scope: 'col', class: 'sh', title: statusInfo(ctx, s)?.desc || null, text: s }));
  return el('div', { class: 'scroller', tabindex: '0', role: 'region', 'aria-label': caption },
    el('table', { class: 'mx' },
      el('caption', { class: 'visually-hidden', text: caption }),
      el('thead', {}, el('tr', {}, el('th', { scope: 'col', class: 'rh', text: firstHead }), heads,
        el('th', { scope: 'col', class: 'sh', text: 'closed today' }))),
      el('tbody', {}, rows),
      foot ? el('tfoot', {}, foot) : null));
}

function switcher(ctx, m) {
  if (m.groups.length < 2) return null;
  return el('nav', { class: 'seg', 'aria-label': 'Label group' }, m.groups.map((g) => el('a', {
    href: ctx.labelsHref({ group: g }), 'aria-current': g === m.group ? 'page' : null, title: groupDesc(ctx, g) || null, text: g,
  })));
}

function groupDesc(ctx, name) {
  return (ctx.meta?.label_groups || []).find((g) => g.name === name)?.desc || '';
}

export async function render(ctx) {
  const mine = ++seq;
  const today = ctx.today();
  const group = groupOf(ctx);
  const params = new URLSearchParams({ since: today });
  if (group) params.set('group', group);
  const m = await api('/api/matrix?' + params);
  if (mine !== seq) return;
  const body = $('#labels-body');
  const scrollers = [':scope > .scroller', '.idle .scroller'];
  const offsets = scrollers.map((sel) => {
    const scroller = body.querySelector(sel);
    return { left: scroller?.scrollLeft || 0, top: scroller?.scrollTop || 0 };
  });
  const main = $('#main');
  const y = main.scrollTop;

  const busy = m.rows.filter((r) => unfinishedOf(m, r) > 0);
  const idle = m.rows.filter((r) => unfinishedOf(m, r) === 0);
  const hasNone = unfinishedOf(m, m.none) > 0 || m.none.closed > 0;
  const noun = m.group ? `${m.group} label` : 'label';
  const caption = m.group ? `Items by ${m.group} label and status` : 'Items by label and status';

  $('#labels-sub').textContent = m.group
    ? `${m.group} · ${m.rows.length} label${m.rows.length === 1 ? '' : 's'}`
    : `${m.rows.length} label${m.rows.length === 1 ? '' : 's'}`;

  const mainRows = busy.map((r) => rowOf(ctx, m, r, today));
  if (hasNone) mainRows.push(plainRow(ctx, m, m.group ? `(no ${m.group} label)` : '(no label)', m.none, today, false));

  const parts = [switcher(ctx, m)];
  if (m.group && groupDesc(ctx, m.group)) parts.push(el('p', { class: 'sec-desc', text: groupDesc(ctx, m.group) }));
  if (!m.rows.length && !hasNone) {
    parts.push(el('p', { class: 'empty', text: `Nothing unfinished carries a ${noun}.` }));
  } else {
    parts.push(tableOf(ctx, m, caption, mainRows, plainRow(ctx, m, 'all', m.totals, today, true)));
  }
  if (idle.length) {
    const d = el('details', { class: 'grp idle', open: foldOpen },
      el('summary', {}, el('span', { class: 'gh', text: `${idle.length} ${noun}${idle.length === 1 ? '' : 's'} with nothing unfinished` }),
        el('span', { class: 'gd', text: 'Only items closed today' })),
      tableOf(ctx, m, `${caption}: nothing unfinished`, idle.map((r) => rowOf(ctx, m, r, today))));
    d.addEventListener('toggle', () => { foldOpen = d.open; });
    parts.push(d);
  }
  parts.push(el('p', { class: 'hint', text: 'A number is a count of items: it opens them in Items. The yellow number is how many of them wait for a person. Closed today counts what was done or cancelled today.' }));
  body.replaceChildren(...parts.filter(Boolean));
  scrollers.forEach((sel, i) => body.querySelector(sel)?.scrollTo(offsets[i]));
  main.scrollTop = y;
}
