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

export function since(t) {
  const m = Math.max(0, Math.floor((Date.now() - new Date(t).getTime()) / 60000));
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

export function avatar(name) {
  if (!name) return el('span', { class: 'av av-nobody', 'aria-hidden': 'true', text: '–' });
  const kind = isPerson(name) ? 'av-person' : 'av-' + agentColor(name);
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
