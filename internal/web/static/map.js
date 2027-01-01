import { api } from './api.js';
import { el, avatar, ref, when } from './dom.js';
import { words, language, switchLanguage, span } from './map-words.js';

const $ = (sel) => document.querySelector(sel);
const PAGE = 40;
const AREAS = 9;
const CELLS = 30;
const MOVING_MS = 60 * 60 * 1000;
const EASE = 'cubic-bezier(.2,.8,.2,1)';
const LIVE_ORDER = ['people', 'progress', 'answers', 'held', 'later'];
// Values of who= that are not a holder of config.toml.
const PEOPLE = '~people';
const NOBODY = '~nobody';
const PARKED = '~parked';
const calm = matchMedia('(prefers-reduced-motion: reduce)');

let data = null;
let seen = '';
let drawn = null;
let lane = null;
let limits = {};
let allAreas = false;
let openedFrom = null;
let request = 0;

const isBoard = (s) => s.who != null || s.label != null || s.q != null || s.all != null;
const routeOf = (s) => JSON.stringify([s.who, s.label, s.group, s.q != null, s.all]);
const unfinished = () => data.items.filter((it) => it.column !== 'finished');
const finished = () => data.items.filter((it) => it.column === 'finished');
const inLane = (items, key) => items.filter((it) => it.column === key);
const isParked = (it) => it.column === 'later' && it.status !== 'open';
const isMoving = (it) => !!it.work && !it.work.waits_for && !it.blocked_by && Date.now() - new Date(it.work.active_at) < MOVING_MS;
const shortName = (name) => name.slice(name.indexOf(':') + 1) || name;
const newest = (items) => items.reduce((a, b) => (!a || b.updated_at > a.updated_at ? b : a), null);
const holderName = (key) => key.split('{')[0].replace(/[\s:/_-]+$/, '') || key;
const icon = (id) => {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('class', 'icon');
  svg.setAttribute('aria-hidden', 'true');
  const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
  use.setAttribute('href', '#i-' + id);
  svg.append(use);
  return svg;
};

function bucketOf(it) {
  if (it.column === 'people') return PEOPLE;
  if (isParked(it)) return PARKED;
  return it.holder || NOBODY;
}

function holderInfo(key) {
  const w = words();
  if (key === PEOPLE) return { name: peopleNames() || w.people, desc: w.peopleDoes };
  if (key === NOBODY) return { name: w.nobody, desc: w.nobodyDoes };
  if (key === PARKED) return { name: w.parked, desc: w.parkedDoes };
  const h = data.holders.find((x) => x.key === key);
  return { name: holderName(key), desc: h?.desc || (h?.kind === 'coordinator' ? w.coordinator : w.agent) };
}

const peopleNames = () => data.holders.filter((h) => h.kind === 'person').map((h) => holderName(h.key)).join(', ');

// areaLabels are the labels the cards of the map stand for: the ones of the
// label group, or without groups the ones that atask itself does not use.
function areaLabels(group) {
  return data.labels.filter((l) => (group ? l.group === group : l.kind === 'names' || l.kind === 'any'));
}

const groupOf = (ctx) => (data.groups.some((g) => g.name === ctx.state.group) ? ctx.state.group : data.groups[0]?.name ?? null);

function counts(items) {
  const w = words();
  const progress = inLane(items, 'progress');
  const moving = progress.filter(isMoving).length;
  const n = (key) => inLane(items, key).length;
  return el('p', { class: 'm-counts' },
    n('people') > 0 && el('span', { class: 'm-c s-people', text: w.count.people(n('people')) }),
    progress.length > 0 && el('span', { class: 'm-c s-progress' + (moving ? ' m-pulse' : ''), text: w.count.progress(progress.length, moving) }),
    n('answers') > 0 && el('span', { class: 'm-c s-answers', text: w.count.answers(n('answers')) }),
    n('held') > 0 && el('span', { class: 'm-c s-held', text: w.count.held(n('held')) }),
    n('later') > 0 && el('span', { class: 'm-c s-later', text: w.count.later(n('later')) }));
}

function latest(items) {
  const it = newest(items);
  return it
    ? el('p', { class: 'm-latest' }, avatar(it.assignee), el('span', { class: 'm-cut', text: it.title }))
    : el('p', { class: 'm-latest dim', text: words().nothing });
}

function cells(items) {
  const sorted = [...items].sort((a, b) => LIVE_ORDER.indexOf(a.column) - LIVE_ORDER.indexOf(b.column));
  return el('div', { class: 'm-cells', 'aria-hidden': 'true' },
    sorted.slice(0, CELLS).map((it) => el('i', { class: 's-' + it.column })),
    items.length > CELLS && el('span', { text: '+' + (items.length - CELLS) }));
}

function hero(ctx, items) {
  const w = words();
  const people = inLane(items, 'people');
  const moving = items.filter(isMoving).length;
  const max = Math.max(1, ...data.days.map((d) => d.count));
  const stat = (n, text, cls, title) => el('div', { class: 'm-stat ' + (cls || ''), title }, el('b', { text: n.toLocaleString('en') }), el('span', { text }));
  return el('section', { class: 'm-hero', 'aria-label': w.summary },
    el('div', { class: 'm-stats' },
      stat(moving, w.moving, moving ? 's-progress' : '', w.movingHint),
      stat(items.length, w.unfinished),
      stat(finished().length, w.finished7)),
    el('a', { class: 'm-card m-people' + (people.length ? ' is-waiting' : ''), href: ctx.mapHref({ who: PEOPLE }) },
      el('div', { class: 'm-card-h' }, el('span', { class: 'm-face' }, icon('person')),
        el('div', {}, el('h2', { text: holderInfo(PEOPLE).name }), el('p', { class: 'dim', text: w.peopleDoes }))),
      el('p', { class: 'm-wait', text: people.length ? w.waitingHere(people.length) : w.noneWaiting })),
    el('figure', { class: 'm-days' },
      el('div', { class: 'm-bars', 'aria-hidden': 'true' }, data.days.map((d, i) => {
        const now = i === data.days.length - 1;
        const bar = el('i');
        bar.style.blockSize = Math.max(3, Math.round(d.count / max * 72)) + 'px';
        return el('div', { class: now ? 'is-now' : null }, el('b', { text: String(d.count) }), bar,
          el('span', { text: now ? w.today : new Date(d.day + 'T00:00').toLocaleDateString(w.weekday, { weekday: 'short' }) }));
      })),
      el('figcaption', { class: 'visually-hidden', text: w.perDay(data.days.map((d) => d.count).join(', ')) })));
}

function holders(ctx, items) {
  const w = words();
  const buckets = Map.groupBy(items.filter((it) => it.column !== 'people'), bucketOf);
  const order = [...data.holders.map((h) => h.key), NOBODY, PARKED];
  const keys = [...buckets.keys()].sort((a, b) => order.indexOf(a) - order.indexOf(b));
  if (!keys.length) return [];
  return [
    keys.length <= 5 && el('div', { class: 'm-wires', 'aria-hidden': 'true' },
      keys.map((k) => el('i', { class: buckets.get(k).some(isMoving) ? 'is-live' : null }))),
    el('section', { class: 'm-holders', 'aria-label': w.who }, keys.map((k) => {
      const list = buckets.get(k);
      const info = holderInfo(k);
      const names = [...new Set(list.map((it) => it.assignee).filter(Boolean))];
      return el('a', { class: 'm-card', href: ctx.mapHref({ who: k }) },
        el('div', { class: 'm-card-h' }, avatar(k.startsWith('~') ? '' : info.name),
          el('div', {}, el('h3', { text: info.name }), el('p', { class: 'dim m-two', title: info.desc, text: info.desc })),
          el('b', { class: 'm-num', text: String(list.length) })),
        !k.startsWith('~') && names.length > 1 && el('p', { class: 'm-names dim m-cut', text: names.map(shortName).join(', ') }),
        counts(list), latest(list));
    })),
  ];
}

function areaCard(ctx, area) {
  const w = words();
  return el('a', { class: 'm-card', href: ctx.mapHref({ label: area.name, group: ctx.state.group }), title: area.desc || null },
    el('div', { class: 'm-card-h' },
      el('div', {}, el('h3', { text: area.title }), el('p', { class: 'dim m-cut', text: area.desc || '' })),
      el('b', { class: 'm-num', text: String(area.items.length) })),
    cells(area.items), counts(area.items), latest(area.items),
    el('p', { class: 'm-fin' }, el('b', { text: String(area.finished) }), ' ' + w.finished7));
}

function areas(ctx, items) {
  const w = words();
  const group = groupOf(ctx);
  const labels = areaLabels(group);
  const names = new Set(labels.map((l) => l.name));
  const done = finished();
  const bare = (it) => !it.labels.some((l) => names.has(l));
  const list = [
    ...labels.map((l) => ({ name: l.name, title: l.name, desc: l.desc,
      items: items.filter((it) => it.labels.includes(l.name)), finished: done.filter((it) => it.labels.includes(l.name)).length })),
    { name: '', title: group ? w.noGroup(group) : w.noLabel, items: items.filter(bare), finished: done.filter(bare).length },
  ].filter((a) => a.items.length).sort((a, b) => b.items.length - a.items.length);
  const shown = allAreas || list.length <= AREAS + 1 ? list : list.slice(0, AREAS);
  const others = data.labels.filter((l) => !names.has(l.name) && ['names', 'guard', 'post', 'group'].includes(l.kind))
    .map((l) => [l, items.filter((it) => it.labels.includes(l.name)).length]).filter(([, n]) => n)
    .sort((a, b) => b[1] - a[1]).slice(0, 12);
  return [
    el('div', { class: 'm-sec' }, el('h2', { text: group || w.areas }),
      data.groups.length > 1 && el('div', { class: 'seg', role: 'group', 'aria-label': w.groupBy }, data.groups.map((g) =>
        el('button', { type: 'button', 'aria-pressed': String(g.name === group), text: g.name, onclick: () => ctx.go({ group: g.name }) })))),
    el('section', { class: 'm-areas', 'aria-label': group || w.areas },
      shown.map((a) => areaCard(ctx, a)),
      list.length > AREAS + 1 && el('button', {
        type: 'button', class: 'm-card m-more', 'aria-expanded': String(allAreas), 'data-key': 'more',
        onclick: () => { allAreas = !allAreas; draw(ctx); },
      }, el('b', { text: allAreas ? w.fewer : w.more }), !allAreas && el('span', { class: 'dim', text: w.moreSub(list.length - AREAS) }))),
    others.length > 0 && [
      el('h2', { class: 'm-sec', text: w.kinds }),
      el('p', { class: 'm-kinds' }, others.map(([l, n]) =>
        el('a', { href: ctx.mapHref({ label: l.name }), title: l.desc || null }, l.name, ' ', el('b', { text: String(n) })))),
    ],
  ];
}

function overview(ctx) {
  const items = unfinished();
  return el('div', { class: 'm-map' },
    hero(ctx, items),
    items.length ? [holders(ctx, items), areas(ctx, items)] : el('p', { class: 'empty', text: words().empty }));
}

function matcher(q) {
  const parts = q.toLowerCase().split(/\s+/).filter(Boolean);
  return (it) => {
    const text = [ref(it.id), it.title, it.assignee, it.thread, ...it.labels].join(' ').toLowerCase();
    return parts.every((p) => text.includes(p));
  };
}

function scopeOf(ctx) {
  const w = words();
  const { who, label, q } = ctx.state;
  const tests = [];
  let title = w.all;
  let desc = w.allSub;
  if (who != null) {
    ({ name: title, desc } = holderInfo(who));
    tests.push((it) => it.column !== 'finished' && bucketOf(it) === who);
  } else if (label) {
    title = label;
    desc = data.labels.find((l) => l.name === label)?.desc || '';
    tests.push((it) => it.labels.includes(label));
  } else if (label === '') {
    const group = groupOf(ctx);
    const names = new Set(areaLabels(group).map((l) => l.name));
    title = group ? w.noGroup(group) : w.noLabel;
    desc = '';
    tests.push((it) => !it.labels.some((l) => names.has(l)));
  }
  if (q) {
    title = who != null || label != null ? `${title}: “${q}”` : `“${q}”`;
    tests.push(matcher(q));
  }
  return { title, desc, test: (it) => tests.every((t) => t(it)) };
}

function stateLine(it) {
  const w = words();
  const t = span(it.updated_at);
  const line = (cls, text, at) => el('span', { class: 'm-state ' + cls, title: w.since(when(at || it.updated_at)), text });
  switch (it.column) {
    case 'finished': return line('is-done', w.done(span(it.closed_at)), it.closed_at);
    case 'people':
    case 'answers': return line('', (it.status === 'waiting' ? w.toAnswer : it.status === 'review' ? w.toCheck : w.toDo)(t));
    case 'held': return line('', w.held(t));
    case 'later': return line('', isParked(it) ? w.aside(it.status, t) : w.notTaken(t));
  }
  const { waits_for: wait, active_at: at } = it.work;
  if (wait) return line('is-stuck', w.isStuck(wait.post, shortName(wait.assignee), span(wait.since)), wait.since);
  return isMoving(it) ? line('is-moving m-pulse', w.isMoving(span(at)), at) : line('', w.isQuiet(span(at)), at);
}

function itemCard(ctx, it) {
  const w = words();
  const kids = it.children;
  const last = it.work?.last_post;
  const blocked = it.blocked_by;
  const chips = [
    it.post && el('span', { class: 'kind' + (it.column === 'people' || it.column === 'answers' ? ' asks' : ''), text: it.post }),
    blocked && el('span', { class: 'm-blocked', title: blocked.map((b) => `${ref(b.id)} ${b.title}`).join('\n') },
      icon('blocked'), w.blocked(blocked.map((b) => ref(b.id)).join(', '))),
    it.parent && el('span', { class: 'm-part', text: w.partOf(ref(it.parent)) }),
    last && !it.work.waits_for && el('span', { class: 'm-part', text: w.lastPost(last.kind) }),
  ].filter(Boolean);
  return el('li', {}, el('a', {
    class: `m-it s-${it.column}` + (it.id === ctx.state.item ? ' is-current' : ''), href: ctx.itemHref(it.id), 'data-id': it.id,
  },
  el('span', { class: 'm-title', text: it.title }),
  chips.length > 0 && el('span', { class: 'm-chips' }, chips),
  kids && el('span', { class: 'm-kids' },
    el('progress', { max: kids.total, value: kids.done, 'aria-hidden': 'true' }),
    el('span', { text: w.children(kids.done, kids.total) })),
  stateLine(it),
  el('span', { class: 'm-by' }, avatar(it.assignee),
    el('span', { class: 'm-cut', title: it.assignee || null, text: it.assignee ? shortName(it.assignee) : w.noOne }),
    it.priority > 0 && el('span', { class: 'prio', text: 'P' + it.priority }),
    el('span', { class: 'ref', text: ref(it.id) }))));
}

function board(ctx, scope) {
  const w = words();
  const items = data.items.filter(scope.test);
  const coordinated = data.holders.some((h) => h.kind === 'coordinator');
  let lanes = data.columns.map((key) => ({ key, items: inLane(items, key) }));
  lanes = ctx.state.who != null ? lanes.filter((l) => l.items.length) : lanes.filter((l) => l.key !== 'held' || l.items.length || coordinated);
  if (!lanes.length) return el('p', { class: 'empty', text: w.nothing });
  const has = (key) => lanes.some((l) => l.key === key && l.items.length);
  if (!lanes.some((l) => l.key === lane)) lane = [...LIVE_ORDER, 'finished'].find(has) ?? lanes[0].key;

  return el('div', { class: 'm-board' },
    lanes.length > 1 && el('div', { class: 'm-tabs', role: 'group', 'aria-label': w.laneChoice }, lanes.map((l) =>
      el('button', {
        type: 'button', class: 's-' + l.key, 'data-key': 'lane-' + l.key, 'aria-pressed': String(l.key === lane),
        onclick: () => { lane = l.key; draw(ctx); },
      }, w.lanes[l.key][0], ' ', el('b', { text: String(l.items.length) })))),
    el('div', { class: 'm-lanes' + (lanes.length === 1 ? ' is-one' : ''), 'data-scroll': 'lanes' }, lanes.map(({ key, items: list }) => {
      const limit = limits[key] ?? PAGE;
      const rest = list.length - limit;
      const [name, hint] = w.lanes[key];
      return el('section', { class: `m-lane s-${key}` + (key === lane ? ' is-on' : ''), 'aria-labelledby': 'm-lane-' + key },
        el('header', { title: hint }, el('h2', { id: 'm-lane-' + key, text: name }), el('b', { class: 'm-num', text: String(list.length) })),
        el('ul', { class: 'm-list', 'data-scroll': key },
          list.slice(0, limit).map((it) => itemCard(ctx, it)),
          !list.length && el('li', { class: 'empty', text: w.nothing }),
          rest > 0 && el('li', {}, el('button', {
            type: 'button', class: 'm-show', 'data-key': 'show-' + key,
            text: w.showMore(Math.min(rest, PAGE * 2), rest),
            onclick: () => { limits[key] = limit + PAGE * 2; draw(ctx); },
          }))));
    })));
}

function head(ctx, scope) {
  const w = words();
  const section = $('#map');
  section.lang = language();
  section.classList.toggle('is-board', !!scope);
  $('#map-heading').textContent = scope ? scope.title : w.title;
  $('#map-sub').textContent = scope ? scope.desc
    : w.sub(unfinished().length, new Set(unfinished().map((it) => it.thread).filter(Boolean)).size);
  const back = $('#map-back');
  back.hidden = !scope;
  back.textContent = w.back;
  back.href = ctx.mapHref({ group: ctx.state.group });
  const all = $('#map-all');
  all.hidden = !!scope;
  all.textContent = w.all;
  all.href = ctx.mapHref({ all: '1' });
  const input = $('#map-q');
  input.placeholder = w.search;
  input.setAttribute('aria-label', w.search);
  if (document.activeElement !== input) input.value = ctx.state.q || '';
  const lang = $('#map-lang');
  lang.textContent = w.other;
  lang.lang = language() === 'ja' ? 'en' : 'ja';
  lang.setAttribute('aria-label', w.otherLabel);
  $('#map-counts').replaceChildren(scope ? counts(unfinished().filter(scope.test)) : '');
}

const cardRects = (body) => new Map([...body.querySelectorAll('.m-it')].map((e) => [e.dataset.id, e.getBoundingClientRect()]));

// slide moves the cards from where they were; a card that changed its column
// tilts on the way.
function slide(body, before) {
  const moves = [];
  for (const e of body.querySelectorAll('.m-it')) {
    const old = before.get(e.dataset.id);
    const now = e.getBoundingClientRect();
    if (now.width && (!old || old.x !== now.x || old.y !== now.y)) moves.push([e, old, now]);
  }
  for (const [e, old, now] of moves) {
    if (!old?.width) {
      e.animate([{ opacity: 0 }, { opacity: 1 }], 400);
      continue;
    }
    const dx = old.x - now.x;
    const from = `translate(${dx}px, ${old.y - now.y}px) rotate(${dx ? 2 : 0}deg)`;
    e.animate([{ transform: from }, { transform: 'none' }], { duration: 550, easing: EASE });
  }
}

function draw(ctx) {
  const body = $('#map-body');
  const route = routeOf(ctx.state);
  const same = drawn === route;
  const scroll = new Map(same ? [...body.querySelectorAll('[data-scroll]')].map((e) => [e.dataset.scroll, [e.scrollLeft, e.scrollTop]]) : []);
  const active = body.contains(document.activeElement) ? document.activeElement : null;
  const selector = active?.dataset.id ? `[data-id="${active.dataset.id}"]` : active?.dataset.key ? `[data-key="${active.dataset.key}"]` : null;
  const before = same && !calm.matches ? cardRects(body) : null;
  if (!same) {
    limits = {};
    lane = null;
  }

  const scope = isBoard(ctx.state) ? scopeOf(ctx) : null;
  head(ctx, scope);
  const page = scope ? board(ctx, scope) : overview(ctx);
  body.replaceChildren(page);

  for (const e of body.querySelectorAll('[data-scroll]')) [e.scrollLeft, e.scrollTop] = scroll.get(e.dataset.scroll) ?? [0, 0];
  const pressed = body.querySelector('.m-tabs [aria-pressed="true"]');
  if (pressed) pressed.parentElement.scrollLeft = pressed.offsetLeft - 24;
  if (same) {
    if (selector) body.querySelector(selector)?.focus({ preventScroll: true });
    if (before?.size) slide(body, before);
  } else if (drawn !== null) {
    if (active) $('#map-heading').focus({ preventScroll: true });
    if (!calm.matches && document.activeElement !== $('#map-q')) grow(page, scope);
  }
  drawn = route;
  openedFrom = null;
}

// grow opens a board out of the card that was selected, and brings the map
// back from a little closer.
function grow(page, scope) {
  const at = page.getBoundingClientRect();
  const box = openedFrom;
  page.style.transformOrigin = box ? `${box.x + box.width / 2 - at.x}px ${box.y + box.height / 2 - at.y}px` : '50% 0';
  const start = scope ? (box ? Math.max(0.2, box.width / at.width) : 0.9) : 1.05;
  page.animate([{ transform: `scale(${start})`, opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: 320, easing: EASE });
}

export async function render(ctx) {
  const mine = ++request;
  if (data && drawn !== routeOf(ctx.state)) draw(ctx);
  const fresh = await api('/api/map');
  if (mine !== request || ctx.state.view !== 'map') return;
  const text = JSON.stringify({ ...fresh, now: '' });
  if (text === seen && drawn === routeOf(ctx.state)) return;
  data = fresh;
  seen = text;
  draw(ctx);
}

export function mark(id) {
  for (const e of document.querySelectorAll('#map .m-it')) e.classList.toggle('is-current', Number(e.dataset.id) === id);
}

export function restoreFocus(id) {
  (document.querySelector(`#map .m-it[data-id="${id}"]`) || $('#main')).focus({ preventScroll: true });
}

export function init(ctx) {
  const redraw = () => {
    if (data && ctx.state.view === 'map' && !document.hidden) draw(ctx);
  };
  $('#map-body').addEventListener('click', (e) => {
    openedFrom = e.target.closest('a.m-card, .m-kinds a')?.getBoundingClientRect() ?? null;
  });
  $('#map-search').addEventListener('submit', (e) => e.preventDefault());
  $('#map-q').addEventListener('input', (e) => {
    const q = e.target.value.trim() || null;
    if (ctx.state.q == null) ctx.go({ q });
    else ctx.replace({ q });
  });
  $('#map-lang').addEventListener('click', () => {
    switchLanguage();
    redraw();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || ctx.state.view !== 'map' || !ctx.state.item || $('#help').open) return;
    if (e.target.matches('input, textarea, select')) return;
    ctx.go({ item: null });
  });
  // The texts tell how long ago things were.
  setInterval(redraw, 60 * 1000);
}
