import { api } from './api.js';
import { el, day, setActor, setPeople, setPosts } from './dom.js';
import * as now from './now.js';
import * as map from './map.js';
import * as items from './items.js';
import * as detail from './detail.js';
import * as timeline from './timeline.js';
import * as labels from './labels.js';

if (new URLSearchParams(location.search).has('t')) {
  history.replaceState(null, '', location.pathname + location.hash);
}

const $ = (sel) => document.querySelector(sel);
const interval = Number(document.querySelector('meta[name="atask-interval"]').content) || 2000;
const defaultView = document.querySelector('meta[name="atask-view"]')?.content === 'now' ? 'now' : 'items';
const VIEWS = { now, map, timeline, items, labels };
const OLD_VIEWS = { board: 'now', list: 'items' };
const FILTERS = ['status', 'assignee', 'label', 'thread', 'q', 'since', 'closed_since'];
const KEYS = [...FILTERS, 'group', 'layout', 'aside'];
const TL_KEYS = ['tl', 'open', 'day'];
const MAP_KEYS = ['who', 'label', 'group', 'q', 'all'];
const EMPTY_MEANS_NONE = new Set(['assignee', 'thread']);

function readHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  const state = { item: Number(p.get('item')) || null };
  const get = (k) => (p.has(k) ? p.get(k).replaceAll('\u0000', '') : null);
  for (const k of [...KEYS, ...MAP_KEYS]) state[k] = get(k);
  const v = OLD_VIEWS[p.get('view')] ?? p.get('view');
  state.view = v in VIEWS ? v : FILTERS.some((k) => p.has(k)) ? 'items' : defaultView;
  state.tl = p.get('tl') === 'days' ? 'days' : 'threads';
  state.open = null;
  state.day = /^\d{4}-\d{2}-\d{2}$/.test(p.get('day') || '') ? p.get('day') : null;
  if (state.view === 'timeline') {
    state.open = get('thread') || null;
    state.thread = null;
  }
  return state;
}

function hashOf(state) {
  const p = new URLSearchParams();
  p.set('view', state.view);
  if (state.view === 'items') {
    for (const k of KEYS) {
      const v = state[k];
      if (v == null || (v === '' && !EMPTY_MEANS_NONE.has(k))) continue;
      p.set(k, v);
    }
  }
  if (state.view === 'labels' && state.group) p.set('group', state.group);
  if (state.view === 'map') {
    for (const k of MAP_KEYS) {
      if (state[k] || (k === 'label' && state[k] === '')) p.set(k, state[k]);
    }
  }
  if (state.view === 'timeline') {
    const tl = state.tl === 'days' ? 'days' : 'threads';
    p.set('tl', tl);
    if (tl === 'threads' && state.open) p.set('thread', state.open);
    if (tl === 'days' && state.day) p.set('day', state.day);
  }
  if (state.item) p.set('item', state.item);
  return '#' + p.toString();
}

let state = readHash();
let meta = null;
let board = null;
let version = null;

const narrow = matchMedia('(width < 900px)');
let listScroll = 0;
let itemOpener = null;

const ctx = {
  get state() { return state; },
  get meta() { return meta; },
  get board() { return board; },
  hashOf,
  href: (partial) => hashOf({ ...blank(), item: state.item, ...partial }),
  itemHref: (id) => hashOf({ ...state, item: id }),
  timelineHref: (partial) => hashOf({ view: 'timeline', tl: 'threads', item: state.item, ...partial }),
  mapHref: (partial) => hashOf({ view: 'map', item: narrow.matches ? null : state.item, ...partial }),
  labelsHref: (partial) => hashOf({ view: 'labels', item: state.item, ...partial }),
  threadHref: (name) => hashOf({ view: 'timeline', tl: 'threads', open: name, item: narrow.matches ? null : state.item }),
  go: (partial) => setState({ ...state, ...partial }),
  replace: (partial) => setState({ ...state, ...partial }, true),
  open: (id, focus) => {
    detail.focusNext(focus);
    if (id === state.item) detail.focus();
    else setState({ ...state, item: id });
  },
  parkedStatuses: () => (meta?.statuses || []).filter((s) => s.kind === 'parked').map((s) => s.name),
  today: () => day(),
  refresh: () => refresh(),
  report: (e) => showError(e),
};

function blank() {
  const s = { view: 'items', item: null };
  for (const k of KEYS) s[k] = null;
  return s;
}

function setState(next, replace) {
  const hash = hashOf(next);
  if (hash === location.hash) {
    apply(readHash());
    return;
  }
  if (replace) {
    history.replaceState(null, '', hash);
    apply(readHash());
  } else {
    location.hash = hash;
  }
}

function showError(e) {
  $('#live').textContent = 'Could not load: ' + e.message;
}

function setTabs() {
  for (const v of Object.keys(VIEWS)) {
    const tab = $('#tab-' + v);
    tab.href = v === 'items' ? hashOf({ ...state, view: 'items', group: state.view === 'labels' || state.view === 'map' ? null : state.group })
      : v === 'timeline' ? hashOf({ view: v, tl: state.tl, item: state.item })
        : v === 'labels' ? hashOf({ view: v, group: state.view === 'labels' ? state.group : null, item: state.item })
          : hashOf({ view: v, item: state.item });
    if (state.view === v) tab.setAttribute('aria-current', 'page');
    else tab.removeAttribute('aria-current');
    $('#' + v).hidden = state.view !== v;
  }
}

function viewChanged(prev, next) {
  if (prev.view !== next.view) return true;
  if (next.view === 'timeline') return TL_KEYS.some((k) => prev[k] !== next[k]);
  if (next.view === 'labels') return prev.group !== next.group;
  if (next.view === 'map') return MAP_KEYS.some((k) => prev[k] !== next[k]);
  return next.view === 'items' && KEYS.some((k) => prev[k] !== next[k]);
}

function apply(next) {
  const prev = state;
  const moved = prev.view !== next.view || (next.view === 'timeline' && (prev.tl !== next.tl || prev.open !== next.open))
    || (next.view === 'map' && viewChanged(prev, next));
  state = next;
  setTabs();
  if (viewChanged(prev, next)) {
    VIEWS[state.view].render(ctx).catch(showError);
    if (moved && !next.item) scrollList(0);
  }
  if (prev.item !== next.item) {
    if (!prev.item && narrow.matches) listScroll = window.scrollY;
    detail.select(ctx, next.item).then(() => {
      if (state.item !== next.item) return;
      if (narrow.matches) {
        if (next.item) window.scrollTo(0, 0);
        else scrollList(moved ? 0 : listScroll);
      }
      if (state.view === 'map') {
        if (next.item) detail.focusHeading();
        else if (!moved) map.restoreFocus(prev.item);
        return;
      }
      if (state.view !== 'items') return;
      if (next.item) detail.focusHeading();
      else if (!moved) items.restoreFocus(prev.item, itemOpener);
    });
  }
  VIEWS[state.view].mark?.(state.item);
}

function scrollList(y) {
  if (narrow.matches) window.scrollTo(0, y);
  else $('#main').scrollTop = y;
}

function setBoard(b) {
  board = b;
  const names = b.people.filter((p) => !p.includes('{'));
  for (const s of b.sections) for (const g of s.groups) if (g.person) names.push(g.assignee);
  setPeople(names);
  const yours = b.sections.find((s) => s.key === 'people')?.groups.find((g) => g.assignee === meta?.actor);
  const n = $('#tab-now-n');
  n.hidden = !yours?.items.length;
  n.textContent = yours ? String(yours.items.length) : '';
  n.setAttribute('aria-label', yours ? `${yours.items.length} your turn` : '');
}

const NOT_IN_CONFIG = 'not in config';
const notInConfigText = 'Not in config.toml any more: set these items to another status.';

function labelTitle(l) {
  if (l.kind === 'deny') return `Refused: ${l.hint}`;
  if (l.kind === 'not allowed') return 'Not in [labels] of config.toml: take it off, or add it there' + (l.hint ? ` (${l.hint})` : '');
  return l.by ? `${l.desc} (by ${l.by})` : l.desc;
}

function fillHelp() {
  $('#status-legend').replaceChildren(...meta.statuses.flatMap((s) => [
    el('dt', { text: s.name }),
    el('dd', {
      text: s.kind === NOT_IN_CONFIG ? notInConfigText
        : s.kind === 'parked' ? `${s.desc} (put aside: not in the unfinished list)` : s.desc,
    }),
  ]));
  const info = meta.label_info;
  const of = (kinds) => info.filter((l) => kinds.includes(l.kind));
  const terms = (list) => list.flatMap((l) => [
    el('dt', { text: l.name }),
    el('dd', {}, l.desc || labelTitle(l), l.by ? el('span', { class: 'by', text: ` (by ${l.by})` }) : null),
  ]);
  const parts = [];
  const section = (title, list, desc) => {
    if (!list.length && !desc) return;
    parts.push(el('p', { class: 'legend-group' }, el('strong', { text: title }), desc ? ': ' : null, desc));
    if (list.length) parts.push(el('dl', { class: 'fields' }, terms(list)));
  };
  if (!meta.labels_listed) parts.push(el('p', { text: 'config.toml has no [labels]: any label may be used.' }));
  section('Labels one by one', of(['names']));
  for (const g of meta.label_groups) {
    const desc = el('span', {}, g.desc, g.by ? el('span', { class: 'by', text: ` (by ${g.by})` }) : null);
    section(`Group ${g.name}`, info.filter((l) => l.kind === 'group' && l.group === g.name), desc);
  }
  section('Labels atask uses', of(['post', 'guard', 'keep']));
  section('Refused', of(['deny']).map((l) => ({ ...l, desc: l.hint })));
  $('#label-legend').replaceChildren(...parts);
}

async function loadMeta() {
  meta = await api('/api/meta');
  $('#actor').textContent = meta.actor;
  setActor(meta.actor);
  setPosts(meta.label_info);
  fillHelp();
  items.setMeta(ctx);
  detail.setMeta(ctx, labelTitle);
}

async function refresh() {
  try {
    setBoard(await api('/api/board'));
    await Promise.all([VIEWS[state.view].render(ctx), detail.load(ctx)]);
    $('#live').textContent = '';
  } catch (e) {
    showError(e);
  }
}

window.addEventListener('hashchange', () => apply(readHash()));
$('#items').addEventListener('click', (event) => {
  const link = event.target.closest('a[data-open]');
  if (!link || event.defaultPrevented || event.button !== 0 ||
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  itemOpener = link;
  if (Number(link.dataset.open) === state.item) detail.focusHeading();
});
$('.skip').addEventListener('click', (event) => {
  event.preventDefault();
  $('#main').focus();
});

// Invoker commands (command="show-modal") where the browser has them; the
// same by click elsewhere.
if (!('command' in HTMLButtonElement.prototype)) {
  $('#help-button').addEventListener('click', () => $('#help').showModal());
  $('#help-close').addEventListener('click', () => $('#help').close());
}

async function poll() {
  if (!document.hidden) {
    try {
      const { version: v } = await api('/api/version');
      if (version !== null && v !== version) {
        await loadMeta();
        await refresh();
      }
      version = v;
    } catch {
      $('#live').textContent = 'atask web is not answering (stopped?)';
    }
  }
  setTimeout(poll, interval);
}

async function start() {
  setTabs();
  detail.init(ctx);
  items.init(ctx);
  map.init(ctx);
  timeline.init(ctx);
  try {
    await loadMeta();
  } catch (e) {
    showError(e);
  }
  await refresh();
  await detail.select(ctx, state.item);
  poll();
}

start();
