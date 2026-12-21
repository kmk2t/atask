import { api } from './api.js';
import { el, card, who, actorName, threadCard } from './dom.js';
import { eventRow } from './timeline.js';

const $ = (sel) => document.querySelector(sel);

const PEOPLE_LIMIT = 20;
const ANSWERS_LIMIT = 12;
const THREADS_LIMIT = 8;
const LATEST_LIMIT = 6;

function section(id, title, n, desc, ...body) {
  return el('section', { class: 'blk', id, 'aria-labelledby': id + '-h' },
    el('h2', { class: 'sec', id: id + '-h' }, title, n == null ? null : el('span', { class: 'n', text: String(n) })),
    desc ? el('p', { class: 'sec-desc', text: desc }) : null,
    body);
}

function cards(ctx, list, limit, more) {
  const shown = list.slice(0, limit);
  const rest = list.length - shown.length;
  return [
    el('div', { class: 'list' }, shown.map((it) => cardFor(ctx, it))),
    rest > 0 ? el('p', { class: 'more' }, el('a', { href: more, text: `${rest} more` }), ' in Items') : null,
  ];
}

function cardFor(ctx, it, actions) {
  return card(it, { href: ctx.itemHref(it.id), current: it.id === ctx.state.item, actions });
}

function peopleSection(ctx, board) {
  const sec = board.sections.find((s) => s.key === 'people');
  if (!board.people.length) {
    return section('now-people', 'Waiting for people', null, null,
      el('p', { class: 'empty', text: 'No person in [assignees]: give a name kind = "person" in config.toml to see the items that wait for people here.' }));
  }
  const groups = [...sec.groups].sort((a, b) => (b.assignee === actorName()) - (a.assignee === actorName()));
  const yours = groups.find((g) => g.assignee === actorName());
  const onlyYours = yours && groups.length === 1;
  const body = groups.map((g) => {
    const mineGroup = g.assignee === actorName();
    const list = g.items.slice(0, PEOPLE_LIMIT).map((it) => cardFor(ctx, it, [
      el('button', {
        type: 'button', class: 'btn', 'data-answer': it.id,
        text: it.status === 'open' ? 'Open' : 'Answer',
        'aria-label': `${it.status === 'open' ? 'Open' : 'Answer'} ${it.title}`,
        onclick: () => ctx.open(it.id, true),
      }),
    ]));
    const rest = g.items.length - PEOPLE_LIMIT;
    return el('div', { class: 'band' + (mineGroup ? ' band-you' : '') },
      onlyYours ? null : el('h3', { class: 'sub-h' }, mineGroup ? 'Your turn' : who(g.assignee), el('span', { class: 'n', text: String(g.items.length) })),
      el('div', { class: 'list' }, list),
      rest > 0 ? el('p', { class: 'more' }, el('a', { href: ctx.href({ assignee: g.assignee }), text: `${rest} more` }), ' in Items') : null);
  });
  if (!body.length) body.push(el('p', { class: 'empty', text: 'Nothing waits for a person.' }));
  return section('now-people', onlyYours ? 'Your turn' : 'Waiting for people', sec.count,
    'Items a person has to do (open) or to answer (waiting, review).', body);
}

function threadsSection(ctx, threads) {
  const active = threads.filter((t) => t.state !== 'closed');
  const shown = active.slice(0, THREADS_LIMIT);
  const rest = active.length - shown.length;
  return section('now-threads', 'Agents at work', active.length,
    'One card per thread with something unfinished. The squares are its reports so far; a card opens its timeline.',
    active.length
      ? el('div', { class: 'list' }, shown.map((t) => threadCard(t, ctx.threadHref(t.thread))))
      : el('p', { class: 'empty', text: 'Nothing at work.' }),
    rest > 0 ? el('p', { class: 'more' }, el('a', { href: ctx.timelineHref({ tl: 'threads' }), text: `${rest} more` }), ' in the timeline') : null);
}

function latestSection(ctx, activity) {
  return section('now-latest', 'Latest', null, null,
    activity.events.length
      ? el('div', { class: 'rows' }, activity.events.map((e) => eventRow(ctx, e)))
      : el('p', { class: 'empty', text: 'Nothing has happened today yet.' }),
    el('p', { class: 'more' }, el('a', { class: 'ghost', href: ctx.timelineHref({ tl: 'days' }), text: 'Open the timeline' })));
}

function others(ctx, board) {
  const lines = [];
  const progress = board.sections.find((s) => s.key === 'progress');
  if (progress.groups.length) {
    lines.push(el('p', {}, el('b', { text: 'In hand: ' }), progress.groups.flatMap((g, i) => [i ? ', ' : null,
      el('a', { href: ctx.href({ assignee: g.assignee, status: 'open' }), text: `${g.assignee} ${g.items.length}` })])));
  }
  lines.push(el('p', {}, el('b', { text: 'Not assigned: ' }),
    board.not_assigned.length
      ? el('a', { href: ctx.href({ assignee: '', status: 'open' }), text: String(board.not_assigned.length) })
      : '0'));
  if (board.parked.length) {
    lines.push(el('p', {}, el('b', { text: 'Put aside: ' }), board.parked.flatMap((p, i) => [i ? ', ' : null,
      el('a', { href: ctx.href({ status: p.status }), text: `${p.status} ${p.count}` })])));
  }
  return section('now-others', 'The rest', null, null, el('div', { class: 'others' }, lines));
}

function jump(id, n, text, cls) {
  return el('button', {
    type: 'button', class: cls || null,
    onclick: () => document.getElementById(id)?.scrollIntoView({ block: 'start' }),
  }, el('b', { text: String(n) }), ' ' + text);
}

export async function render(ctx) {
  const board = ctx.board || await api('/api/board');
  const [{ threads }, activity] = await Promise.all([
    api('/api/threads'),
    api(`/api/activity?day=${ctx.today()}&limit=${LATEST_LIMIT}`),
  ]);
  const people = board.sections.find((s) => s.key === 'people');
  const answers = board.sections.find((s) => s.key === 'answers');
  const yours = people.groups.find((g) => g.assignee === actorName());
  const active = threads.filter((t) => t.state !== 'closed').length;
  $('#now-date').textContent = new Date().toDateString();
  $('#now-body').replaceChildren(
    el('div', { class: 'sum' },
      yours ? jump('now-people', yours.items.length, 'your turn', 's-you') : jump('now-people', people.count, 'for people'),
      jump('now-answers', answers.count, 'to check'),
      jump('now-threads', active, 'at work')),
    peopleSection(ctx, board),
    section('now-answers', 'Waiting for an answer or a check', answers.count,
      'Questions, requests and finished work that an agent, or nobody yet, has to answer or check.',
      answers.count
        ? cards(ctx, answers.groups.flatMap((g) => g.items), ANSWERS_LIMIT, ctx.href({ status: 'waiting,review' }))
        : el('p', { class: 'empty', text: 'Nothing.' })),
    threadsSection(ctx, threads),
    others(ctx, board),
    latestSection(ctx, activity));
  mark(ctx.state.item);
}

export function mark(id) {
  for (const c of document.querySelectorAll('#now .card[data-id]')) {
    c.classList.toggle('is-current', Number(c.dataset.id) === id);
  }
}
