export const ref = (id) => 'atask-' + id;

export const UNFINISHED = ['open', 'waiting', 'review'];
export const STOPPED = ['waiting', 'review'];

// el makes an element. props: class, text, on<event> (a function), or an
// attribute (null and false leave it out). Children may be nested arrays.
export function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k === 'text') e.textContent = v;
    else if (k.startsWith('on') && typeof v === 'function') e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of children.flat(Infinity)) {
    if (c != null && c !== false) e.append(c);
  }
  return e;
}

const SVG = 'http://www.w3.org/2000/svg';

export function icon(name) {
  const svg = document.createElementNS(SVG, 'svg');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', 'icon');
  const use = document.createElementNS(SVG, 'use');
  use.setAttribute('href', '#i-' + name);
  svg.append(use);
  return svg;
}

export function linkify(text) {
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

export function day(t = new Date()) {
  const d = t instanceof Date ? t : new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

export function when(t) {
  if (!t) return '';
  const d = new Date(t);
  if (Number.isNaN(d.getTime())) return t.slice(0, 16).replace('T', ' ');
  const now = new Date();
  const clock = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
  if (day(d) === day(now)) return clock;
  const date = `${d.getDate()} ${MONTHS[d.getMonth()]}`;
  return d.getFullYear() === now.getFullYear() ? `${date} ${clock}` : `${date} ${d.getFullYear()}`;
}

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

// clock is the hour and minute of a stored time.
export function clock(t) {
  const d = new Date(t);
  if (Number.isNaN(d.getTime())) return t.slice(11, 16);
  return String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
}

// dayName names a day (yyyy-MM-dd): "Today · Mon 21 Dec".
export function dayName(d) {
  const [y, m, n] = d.split('-').map(Number);
  const date = new Date(y, m - 1, n);
  if (Number.isNaN(date.getTime())) return d;
  const name = `${WEEKDAYS[date.getDay()]} ${n} ${MONTHS[m - 1]}` + (y === new Date().getFullYear() ? '' : ` ${y}`);
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (d === day(today)) return 'Today · ' + name;
  if (d === day(yesterday)) return 'Yesterday · ' + name;
  return name;
}

export function since(t) {
  const m = Math.max(0, Math.floor((Date.now() - new Date(t).getTime()) / 60000));
  return duration(m);
}

// duration writes a number of minutes as 5m, 2h 10m or 3d 4h.
export function duration(m) {
  if (Number.isNaN(m)) return '';
  if (m < 60) return m + 'm';
  if (m < 24 * 60) return Math.floor(m / 60) + 'h' + (m % 60 ? ' ' + (m % 60) + 'm' : '');
  const d = Math.floor(m / (24 * 60));
  const h = Math.floor((m % (24 * 60)) / 60);
  return d + 'd' + (h ? ' ' + h + 'h' : '');
}

let people = new Set();

export function setPeople(names) {
  people = new Set(names);
}

export const isPerson = (name) => !!name && people.has(name);

function agentColor(name) {
  const key = name.split(':')[0];
  let h = 0;
  for (const c of key) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return 'c' + (h % 5);
}

// tone is the colour of a name: person, c0 … c4 for agents, or nobody.
export const tone = (name) => (!name ? 'nobody' : isPerson(name) ? 'person' : agentColor(name));

export function avatar(name) {
  if (!name) return el('span', { class: 'av av-nobody', 'aria-hidden': 'true', text: '–' });
  const kind = 'av-' + tone(name);
  return el('span', { class: 'av ' + kind, 'aria-hidden': 'true', text: name.split(':')[0].slice(0, 1).toUpperCase() });
}

export function who(name, opts = {}) {
  return el('span', { class: 'who' }, avatar(name), el('span', { class: 'nm', title: name || null, text: name || opts.nobody || 'nobody' }));
}

export const statusPill = (s) => el('span', { class: 'st st-' + s }, el('i'), s);
export const labelChip = (l) => el('span', { class: 'tag', text: l });

let postNames = new Set();

export function setPosts(info) {
  postNames = new Set(info.filter((l) => l.kind === 'post').map((l) => l.name));
}

export const postKind = (it) => it.labels.find((l) => postNames.has(l)) || '';
export const kindChip = (k, status) => el('span', { class: 'kind' + (STOPPED.includes(status) ? ' asks' : ''), text: k });

let actor = '';
export function setActor(name) {
  actor = name;
}
export const actorName = () => actor;
export const mine = (it) => isPerson(actor) && it.assignee === actor && UNFINISHED.includes(it.status);

export function timeOf(it) {
  if (STOPPED.includes(it.status)) return el('span', { class: 'time', title: it.updated_at, text: 'for ' + since(it.updated_at) });
  return el('time', { class: 'time', datetime: it.updated_at, title: it.updated_at, text: when(it.updated_at) });
}

// stateTag is whose turn a thread (from /api/threads) is, and since when.
export function stateTag(t) {
  if (t.state === 'waiting') {
    return el('span', { class: 'turn ' + (t.person ? 't-you' : 't-wait') },
      (t.turn ? 'waiting for ' + t.turn : 'waiting') + ' · ' + since(t.since));
  }
  if (t.state === 'working') return el('span', { class: 'turn t-working', text: 'working · ' + (t.turn || '') });
  return el('span', { class: 'turn t-closed', text: 'closed ' + when(t.since) });
}

function steps(t) {
  if (!t.posts.length) return null;
  return el('span', { class: 'steps', role: 'img', 'aria-label': 'Reports: ' + t.posts.map((p) => p.kind).join(', ') },
    t.posts.map((p) => {
      const pending = STOPPED.includes(p.status);
      const cls = pending ? (isPerson(p.assignee) ? ' pend-you' : ' pend') : '';
      return el('span', { class: 'step' + cls, title: `${p.kind} (${p.status})`, text: p.kind.slice(0, 1) });
    }));
}

// threadCard is a thread as Now and the timeline show it; the title links to href.
export function threadCard(t, href) {
  const work = t.work;
  const title = t.awaiting && t.awaiting.id !== work?.id ? t.awaiting : work;
  const kind = t.awaiting && t.posts.find((p) => p.id === t.awaiting.id)?.kind;
  return el('article', { class: 'card' + (t.state === 'waiting' && t.person ? ' is-you' : ''), 'data-thread': t.thread },
    el('div', { class: 'card-top' },
      el('span', { class: 'thread-name', text: t.thread }),
      el('span', { class: 'grow' }),
      stateTag(t)),
    el('a', { class: 'card-title', href, text: title ? title.title : t.thread }),
    el('div', { class: 'card-meta' },
      kind ? kindChip(kind, 'waiting') : null,
      work && title !== work ? el('span', { class: 'dim', text: 'work: ' + work.title }) : null,
      el('span', { class: 'grow' }),
      steps(t),
      work?.assignee ? who(work.assignee) : null));
}

// card is an item as Now and Items show it. The title is the link that opens
// the item; the whole card is its target. opts.hide leaves parts out
// ('status', 'who'), opts.actions are buttons under it, opts.href the link.
export function card(it, opts = {}) {
  const hide = new Set(opts.hide || []);
  const kind = postKind(it);
  const you = mine(it);
  const labels = it.labels.filter((l) => l !== kind);
  return el('article', { class: 'card' + (you ? ' is-you' : '') + (opts.current ? ' is-current' : ''), 'data-id': it.id },
    el('div', { class: 'card-top' },
      el('span', { class: 'ref', text: ref(it.id) }),
      it.priority ? el('span', { class: 'prio', text: 'P' + it.priority }) : null,
      hide.has('status') ? null : statusPill(it.status),
      kind ? kindChip(kind, it.status) : null,
      you ? el('span', { class: 'turn t-you', text: 'Your turn' }) : null,
      el('span', { class: 'grow' }),
      timeOf(it)),
    el('a', { class: 'card-title', href: opts.href, 'data-open': it.id, text: it.title }),
    labels.length || it.thread || !hide.has('who')
      ? el('div', { class: 'card-meta' },
        labels.map(labelChip),
        it.thread ? el('span', { class: 'thread', text: it.thread }) : null,
        el('span', { class: 'grow' }),
        hide.has('who') ? null : who(it.assignee))
      : null,
    opts.actions?.length ? el('div', { class: 'act' }, opts.actions) : null);
}
