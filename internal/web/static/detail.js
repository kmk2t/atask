import { api, errorText } from './api.js';
import {
  el, icon, ref, linkify, webLink, isOverdue, when, dayName, since, statusPill, labelChip, kindChip, postKind, avatar, mine, UNFINISHED,
} from './dom.js';

const $ = (sel) => document.querySelector(sel);
const NOT_IN_CONFIG = 'not in config';

let current = null;
let shown = null;
let focusWanted = false;
const drafts = new Map();

export function focusNext(f) {
  focusWanted = !!f;
}

export function focus() {
  $('#reply-body').focus();
}

export function focusHeading() {
  $('#detail').scrollTop = 0;
  ($('#detail-heading') || $('.d-back'))?.focus({ preventScroll: true });
}

export function setMeta(ctx, labelTitle) {
  const st = $('#status-select');
  const keep = st.value;
  st.replaceChildren(...ctx.meta.statuses.filter((s) => s.kind !== NOT_IN_CONFIG)
    .map((s) => el('option', { value: s.name, text: s.name, title: s.desc })));
  if (keep) setStatusSelect(keep);
  $('#label-options').replaceChildren(...ctx.meta.label_info
    .filter((l) => l.kind !== 'deny' && l.kind !== 'not allowed')
    .map((l) => el('option', { value: l.name, label: labelTitle(l) })));
}

function setStatusSelect(status) {
  const st = $('#status-select');
  st.querySelector('option[data-gone]')?.remove();
  if (![...st.options].some((o) => o.value === status)) {
    st.append(el('option', { value: status, text: `${status} (not in config)`, disabled: true, 'data-gone': '1' }));
  }
  st.value = status;
}

export async function select(ctx, id) {
  if (id !== current) {
    const box = $('#reply-body');
    if (current) {
      if (box.value) drafts.set(current, box.value);
      else drafts.delete(current);
    }
    box.value = drafts.get(id) || '';
    $('#result').textContent = '';
    current = id;
    shown = null;
  }
  await load(ctx);
  if (focusWanted && current) {
    focusWanted = false;
    focus();
  }
}

function turnBand(it) {
  const closed = it.status === 'done' || it.status === 'cancelled';
  let text;
  let who = '';
  if (closed) {
    text = 'Closed ' + when(it.closed_at);
  } else if (!UNFINISHED.includes(it.status)) {
    text = 'Put aside: nobody has the turn';
  } else if (mine(it)) {
    who = it.assignee;
    text = (it.status === 'waiting' ? 'Your turn to answer' : it.status === 'review' ? 'Your turn to check' : 'Your turn')
      + ' · for ' + since(it.updated_at);
  } else if (it.assignee) {
    who = it.assignee;
    text = 'Turn: ' + it.assignee + ' · for ' + since(it.updated_at);
  } else {
    text = 'Nobody has taken this yet · for ' + since(it.updated_at);
  }
  return el('div', { class: 'd-turn' + (mine(it) ? ' is-you' : '') + (closed ? ' is-closed' : '') }, avatar(who), el('span', { text }));
}

function reportSection(report) {
  const heading = el('div', { class: 'd-h' }, el('h3', { id: 'report-heading', text: 'Report' }));
  if (!report) return [heading, el('p', { class: 'empty', text: 'No report yet.' })];
  heading.append(el('span', { class: 'copy' },
    el('button', { type: 'button', class: 'ghost copy-button', command: '--copy', commandfor: 'report-text', 'aria-label': 'Copy the report' },
      'Copy'),
    el('span', { class: 'tip', role: 'status' })));
  return [heading, el('div', { id: 'report-text', class: 'pre box', 'aria-labelledby': 'report-heading' }, linkify(report))];
}

function render(ctx, it) {
  const kind = postKind(it);
  const back = ctx.hashOf({ ...ctx.state, item: null });
  const times = [['created', it.created_at], ['updated', it.updated_at], ['closed', it.closed_at]]
    .filter(([, t]) => t)
    .map(([k, t]) => el('span', {}, k + ' ', el('time', { datetime: t, title: t, text: when(t) })));
  const comments = it.comments.map((c) => el('article', { class: 'cm' },
    avatar(c.author),
    el('div', {},
      el('p', { class: 'ch' }, el('b', { text: c.author || '(unknown)' }), ' · ',
        el('time', { datetime: c.created_at, title: c.created_at, text: when(c.created_at) })),
      el('div', { class: 'pre' }, linkify(c.body)))));
  $('#detail-view').replaceChildren(...[
    el('div', { class: 'd-head' },
      el('a', { class: 'ghost d-back', href: back, 'aria-label': 'Back to the list', text: '← Back' }),
      el('span', { class: 'ref', text: ref(it.id) }),
      it.priority ? el('span', { class: 'prio', text: 'P' + it.priority }) : null,
      statusPill(it.status),
      kind ? kindChip(kind, it.status) : null),
    el('h2', { id: 'detail-heading', class: 'd-title', tabindex: '-1', text: it.title }),
    turnBand(it),
    el('div', { class: 'card-meta' },
      it.labels.filter((l) => l !== kind).map(labelChip),
      it.thread ? el('a', { class: 'thread', href: ctx.threadHref(it.thread), text: it.thread }) : null),
    it.due && el('p', { class: 'd-due' + (isOverdue(it) ? ' is-late' : '') },
      (isOverdue(it) ? 'Overdue: ' : 'Due '), el('time', { datetime: it.due, text: dayName(it.due) })),
    it.links.length > 0 && el('ul', { class: 'd-links', 'aria-label': 'Links' }, it.links.map((l) => el('li', {}, icon('link'), webLink(l)))),
    el('p', { class: 'd-times' }, times),
    el('h3', { class: 'd-h', text: 'Description' }),
    it.body ? el('div', { class: 'pre box' }, linkify(it.body)) : el('p', { class: 'empty', text: 'No description.' }),
    ...reportSection(it.report),
    el('h3', { class: 'd-h', text: `Comments (${it.comments.length})` }),
    comments.length ? el('div', { class: 'cms' }, comments) : el('p', { class: 'empty', text: 'No comments yet.' }),
  ].filter(Boolean));
  document.title = `${ref(it.id)} ${it.title} · atask`;
}

export async function load(ctx) {
  const aside = $('#detail');
  const id = current;
  if (!id) {
    aside.hidden = true;
    $('#empty-detail').hidden = false;
    document.title = 'atask';
    return;
  }
  let it;
  try {
    it = await api('/api/items/' + id);
  } catch (e) {
    if (id !== current) return;
    aside.hidden = false;
    $('#empty-detail').hidden = true;
    $('#detail-view').replaceChildren(
      el('a', { class: 'ghost d-back', href: ctx.hashOf({ ...ctx.state, item: null }), text: '← Back' }),
      el('p', { class: 'error', role: 'alert', text: e.message }));
    $('#more').hidden = true;
    $('#composer').hidden = true;
    return;
  }
  if (id !== current) return;
  const active = document.activeElement;
  const focusSelector = active.id === 'detail-heading' ? '#detail-heading' : active.matches('.d-back') ? '.d-back' : null;
  render(ctx, it);
  shown = it;
  $('#more').hidden = false;
  $('#composer').hidden = false;
  $('#item-label-options').replaceChildren(...it.labels.map((l) => el('option', { value: l })));
  if (document.activeElement !== $('#status-select')) setStatusSelect(it.status);
  const prio = $('#priority-input');
  if (document.activeElement !== prio) prio.value = it.priority;
  const closed = it.status === 'done' || it.status === 'cancelled';
  const done = $('#done-button');
  done.hidden = closed;
  done.textContent = it.status === 'waiting' ? 'Answer and close' : 'Done';
  $('#reply-body').placeholder = it.status === 'waiting' && mine(it) ? 'Your answer' : 'Comment, or a note to close with';
  aside.hidden = false;
  $('#empty-detail').hidden = true;
  if (focusSelector) $(focusSelector).focus({ preventScroll: true });
}

async function act(ctx, form, button, path, body, done, after) {
  const result = $('#result');
  const id = current;
  button.disabled = true;
  result.className = 'result';
  try {
    const r = await api(`/api/items/${id}/${path}`, body);
    result.textContent = r.changed ? done : 'Nothing changed.';
    after?.();
    await ctx.refresh();
  } catch (e) {
    result.className = 'result error';
    result.textContent = errorText(e);
  } finally {
    button.disabled = false;
  }
}

export function init(ctx) {
  const composer = $('#composer');
  const box = $('#reply-body');
  composer.addEventListener('submit', (e) => {
    e.preventDefault();
    const button = e.submitter || $('#comment-button');
    const text = box.value;
    const clear = () => {
      if (box.value === text) box.value = '';
      drafts.delete(current);
    };
    if (button.value === 'done') {
      act(ctx, composer, button, 'done', { note: text }, `${ref(current)} is done.`, clear);
    } else {
      act(ctx, composer, button, 'comment', { body: text }, 'Comment added.', clear);
    }
  });
  // ⌘/Ctrl + Enter comments. Not while an IME is composing (Safari reports
  // the composing Enter as keyCode 229).
  box.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.isComposing || e.keyCode === 229) return;
    e.preventDefault();
    composer.requestSubmit($('#comment-button'));
  });
  $('#report-body').addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.isComposing || e.keyCode === 229) return;
    e.preventDefault();
    $('#report-form').requestSubmit();
  });
  const on = (id, fn) => $(id).addEventListener('submit', (e) => {
    e.preventDefault();
    fn(e.target, e.target.querySelector('button[type="submit"]'));
  });
  on('#status-form', (form, button) => {
    const status = form.elements.status.value;
    act(ctx, form, button, 'status', { status }, `Status set to ${status}.`);
  });
  on('#priority-form', (form, button) => {
    const priority = Number(form.elements.priority.value);
    act(ctx, form, button, 'priority', { priority }, priority ? `Priority set to ${priority}.` : 'Priority removed.');
  });
  on('#labels-form', (form, button) => {
    const { add, remove } = form.elements;
    act(ctx, form, button, 'labels', { add: [add.value], remove: [remove.value] }, 'Labels changed.', () => form.reset());
  });
  on('#report-form', (form, button) => {
    act(ctx, form, button, 'report', { body: form.elements.body.value }, 'Added to the report.', () => form.reset());
  });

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
}

export const shownItem = () => shown;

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

async function copyReport(button, target) {
  const text = target.innerText.trim();
  if (!text) return;
  if (window.isSecureContext && navigator.clipboard) {
    try {
      await navigator.clipboard.writeText(text);
      copyFeedback(button, 'Copied');
      return;
    } catch {
    }
  }
  const range = document.createRange();
  range.selectNodeContents(target);
  const sel = getSelection();
  sel.removeAllRanges();
  sel.addRange(range);
  copyFeedback(button, 'Selected: copy it from the menu', true);
}
