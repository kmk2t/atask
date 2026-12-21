import { api } from './api.js';
import {
  el, ref, linkify, when, clock, day, dayName, duration, statusPill, labelChip, kindChip, who, tone,
  threadCard, stateTag, UNFINISHED,
} from './dom.js';

const $ = (sel) => document.querySelector(sel);

let seq = 0;
let threads = null;
let shownThread = null;
let backTo = null;
let days = [];
let firstDay = null;
let kindFilter = 'all';

export function eventRow(ctx, e) {
  const it = e.item;
  const what = e.type === 'comment'
    ? [e.closes ? 'closed by ' : 'comment by ', who(e.author)]
    : e.type === 'closed' ? 'closed' : 'new';
  return el('div', { class: 'row' + (e.type === 'closed' || e.closes ? ' r-closed' : '') },
    el('time', { class: 'rt', datetime: e.at, title: e.at, text: clock(e.at) }),
    el('div', { class: 'rb' },
      el('div', { class: 'rm' },
        el('span', { class: 'what' }, what),
        e.kind ? kindChip(e.kind, it.status) : null,
        it.labels.filter((l) => l !== e.kind).map(labelChip),
        it.thread ? el('a', { class: 'thread', href: ctx.threadHref(it.thread), text: it.thread }) : null),
      el('a', { class: 'rt-title', href: ctx.itemHref(it.id), 'data-open': it.id },
        el('span', { class: 'ref', text: ref(it.id) + ' ' }), it.title),
      e.body ? el('p', { class: 'quote', text: e.body }) : null));
}

function setSub(text) {
  $('#timeline-sub').textContent = text;
}

function setTabs(ctx) {
  for (const tl of ['threads', 'days']) {
    const a = $('#tl-' + tl);
    a.href = ctx.timelineHref({ tl });
    if (ctx.state.tl === tl) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  }
}

export async function render(ctx) {
  const s = ctx.state;
  setTabs(ctx);
  const mine = ++seq;
  const show = (id) => {
    for (const p of ['#tl-list', '#tl-flow', '#tl-dayview']) $(p).hidden = p !== id;
  };
  if (s.tl === 'days') {
    await loadDays(ctx, s.day || ctx.today());
    if (mine !== seq) return;
    show('#tl-dayview');
    renderDays(ctx);
  } else if (s.open) {
    const data = await api('/api/thread?name=' + encodeURIComponent(s.open));
    if (mine !== seq) return;
    show('#tl-flow');
    const fresh = shownThread !== s.open;
    shownThread = backTo = s.open;
    renderFlow(ctx, data);
    if (fresh) $('#flow-heading').focus({ preventScroll: true });
  } else {
    threads = (await api('/api/threads?since=' + ctx.today())).threads;
    if (mine !== seq) return;
    show('#tl-list');
    shownThread = null;
    renderThreads(ctx);
    if (backTo) {
      [...document.querySelectorAll('#thread-list .card')].find((c) => c.dataset.thread === backTo)
        ?.querySelector('.card-title')?.focus();
      backTo = null;
    }
  }
}

function renderThreads(ctx) {
  if (!threads) return;
  const q = $('#thread-filter').value.trim().toLowerCase();
  const list = q ? threads.filter((t) => t.thread.toLowerCase().includes(q)) : threads;
  setSub(`${list.length} thread${list.length === 1 ? '' : 's'}`);
  $('#thread-list').replaceChildren(list.length
    ? el('div', { class: 'list' }, list.map((t) => threadCard(t, ctx.threadHref(t.thread))))
    : el('p', { class: 'empty', text: q ? 'No thread matches.' : 'No thread has anything unfinished or was updated today.' }));
}

function nowLine(s) {
  if (s.state === 'waiting') return { cls: s.person ? ' n-you' : '', text: 'Now: waiting for ' + (s.turn || 'nobody') };
  if (s.state === 'working') return { cls: '', text: `Now: in hand (${s.turn})` };
  return { cls: ' n-closed', text: 'Closed ' + when(s.since) };
}

function flowRow(ctx, r, items) {
  if (r.type === 'gap') {
    const you = r.wait && r.person;
    return el('li', { class: 'gap' + (r.wait ? ' g-wait g-' + tone(r.turn) : '') },
      el('span', { class: 'ft' }), el('span', { class: 'rail' }),
      el('div', { class: 'nb' }, el('span', {
        class: you ? 'gap-you' : r.wait ? 'gap-wait' : null,
        text: (r.wait ? `waiting for ${r.turn || 'nobody'} · ` : '') + duration(r.minutes),
      })));
  }
  const of = items.get(r.item_id);
  const it = r.type === 'item' ? r.item : of?.item;
  const time = el('time', { class: 'ft', datetime: r.at, title: r.at, text: clock(r.at) });
  if (r.type === 'item') {
    return el('li', { class: 'node' }, time, el('span', { class: 'rail' }, el('i', { class: 'dot' })),
      el('div', { class: 'nb' },
        el('div', { class: 'nh' },
          el('span', { class: 'ref', text: ref(it.id) }),
          r.kind ? kindChip(r.kind, it.status) : el('span', { class: 'kind', text: 'item' }),
          UNFINISHED.includes(it.status) || !r.kind ? statusPill(it.status) : null,
          it.assignee ? who(it.assignee) : null),
        el('a', { class: 'nt', href: ctx.itemHref(it.id), 'data-open': it.id, text: it.title }),
        r.body ? el('p', { class: 'nx', text: r.body }) : null));
  }
  const on = el('a', { class: 'on', href: ctx.itemHref(r.item_id), 'data-open': r.item_id, title: it?.title || null },
    '↳ ' + ref(r.item_id) + (of?.kind ? ' ' + of.kind : ''));
  if (r.type === 'closed') {
    return el('li', { class: 'node r-closed' }, time, el('span', { class: 'rail' }, el('i', { class: 'dot dot-closed' })),
      el('div', { class: 'nb' }, el('div', { class: 'nh' }, el('b', { text: 'closed' }), on)));
  }
  return el('li', { class: 'reply' + (r.closes ? ' r-closed' : '') }, time,
    el('span', { class: 'rail' }, el('i', { class: 'dot dot-' + tone(r.author) })),
    el('div', { class: 'nb' },
      el('div', { class: 'nh' }, el('b', { text: r.author || '(unknown)' }), r.closes ? 'closed with' : 'commented', on),
      el('p', { class: 'nx' }, linkify(r.body))));
}

function renderFlow(ctx, data) {
  const s = data.summary;
  const items = new Map(data.rows.filter((r) => r.type === 'item').map((r) => [r.item.id, { item: r.item, kind: r.kind }]));
  const rows = [];
  let lastDay = null;
  for (const r of data.rows) {
    if (r.type !== 'gap') {
      const d = day(r.at);
      if (d !== lastDay) rows.push(el('li', { class: 'dayrow', text: dayName(d) }));
      lastDay = d;
    }
    rows.push(flowRow(ctx, r, items));
  }
  const end = nowLine(s);
  rows.push(el('li', { class: 'nowrow' + end.cls },
    el('span', { class: 'ft', text: s.state === 'closed' ? '' : clock(new Date().toISOString()) }),
    el('span', { class: 'rail' }, el('i', { class: 'dot' })),
    el('div', { class: 'nb' }, el('span', { text: end.text }))));
  setSub(`${items.size} item${items.size === 1 ? '' : 's'}`);
  $('#tl-flow').replaceChildren(
    el('a', { class: 'back', href: ctx.timelineHref({ tl: 'threads' }), text: '← All threads' }),
    el('div', { class: 'card-top flow-head' },
      el('h2', { id: 'flow-heading', class: 'thread-name', tabindex: '-1', text: s.thread }),
      el('span', { class: 'grow' }),
      stateTag(s),
      s.work?.assignee ? who(s.work.assignee) : null),
    el('ol', { class: 'flow', 'aria-labelledby': 'flow-heading' }, rows));
}

async function fetchDay(d) {
  return api('/api/activity?day=' + d);
}

async function loadDays(ctx, start) {
  if (start !== firstDay) {
    firstDay = start;
    days = [];
    kindFilter = 'all';
  }
  const want = days.length ? days.map((x) => x.day) : [start];
  days = await Promise.all(want.map(fetchDay));
}

async function earlier(ctx, d) {
  const mine = ++seq;
  const data = await fetchDay(d);
  if (mine !== seq || days.some((x) => x.day === d)) return;
  days.push(data);
  renderDays(ctx);
  document.getElementById('day-' + d)?.focus();
}

const matches = (e) => kindFilter === 'all' || (kindFilter === '' ? !e.kind : e.kind === kindFilter);

function counts(events) {
  const n = (f) => events.filter(f).length;
  const created = n((e) => e.type === 'new');
  const closed = n((e) => e.type === 'closed' || e.closes);
  const comments = n((e) => e.type === 'comment');
  return `${created} new · ${closed} closed · ${comments} comment${comments === 1 ? '' : 's'}`;
}

function renderDays(ctx) {
  const view = $('#tl-dayview');
  const keepFocus = view.querySelector('.kinds')?.contains(document.activeElement);
  const kinds = [...new Set(days.flatMap((d) => d.events.map((e) => e.kind)).filter(Boolean))].sort();
  if (kindFilter !== 'all' && kindFilter !== '' && !kinds.includes(kindFilter)) kindFilter = 'all';
  const chip = (value, text) => el('button', {
    type: 'button', 'aria-pressed': String(kindFilter === value), text,
    onclick: () => { kindFilter = value; renderDays(ctx); },
  });
  const last = days[days.length - 1];
  setSub(days.length === 1 ? days[0].day : `${last.day} – ${days[0].day}`);
  view.replaceChildren(
    el('div', { class: 'fchips kinds', role: 'group', 'aria-label': 'Show' },
      chip('all', 'All'), kinds.map((k) => chip(k, k)), chip('', 'Items')),
    ...days.map((d) => {
      const shown = d.events.filter(matches);
      return el('section', { class: 'blk day', 'aria-labelledby': 'day-' + d.day },
        el('div', { class: 'dayh' },
          el('h2', { id: 'day-' + d.day, tabindex: '-1', text: dayName(d.day) }),
          el('span', { text: counts(d.events) })),
        shown.length
          ? el('div', { class: 'rows' }, shown.map((e) => eventRow(ctx, e)))
          : el('p', { class: 'empty', text: d.events.length ? 'Nothing of this kind.' : 'Nothing happened.' }),
        d.total > d.events.length ? el('p', { class: 'more', text: `The newest ${d.events.length} of ${d.total}.` }) : null);
    }),
    last.prev
      ? el('p', {}, el('button', {
        type: 'button', class: 'btn alt', text: 'Earlier: ' + dayName(last.prev),
        onclick: () => earlier(ctx, last.prev).catch(ctx.report),
      }))
      : el('p', { class: 'empty', text: 'Nothing earlier.' }));
  if (keepFocus) view.querySelector('.kinds button[aria-pressed="true"]').focus({ preventScroll: true });
}

export function init(ctx) {
  $('#thread-filter').addEventListener('input', () => renderThreads(ctx));
}
