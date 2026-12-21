import { api } from './api.js';
import { el, card, who, when, since, isPerson, actorName, kindChip } from './dom.js';

const $ = (sel) => document.querySelector(sel);

const PEOPLE_LIMIT = 20;
const ANSWERS_LIMIT = 12;
const THREADS_LIMIT = 8;

let threadsOpen = false;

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

function stateTag(t) {
  if (t.state === 'waiting') {
    const you = t.person;
    return el('span', { class: 'turn ' + (you ? 't-you' : 't-wait') },
      (t.turn ? 'waiting for ' + t.turn : 'waiting') + ' · ' + since(t.since));
  }
  if (t.state === 'working') return el('span', { class: 'turn t-working', text: 'working · ' + (t.turn || '') });
  return el('span', { class: 'turn t-closed', text: 'closed ' + when(t.since) });
}

function steps(t) {
  if (!t.posts.length) return null;
  return el('span', { class: 'steps', role: 'img', 'aria-label': 'Reports: ' + t.posts.map((p) => p.kind).join(', ') },
    t.posts.map((p) => {
      const pending = p.status === 'waiting' || p.status === 'review';
      const cls = pending ? (isPerson(p.assignee) ? ' pend-you' : ' pend') : '';
      return el('span', { class: 'step' + cls, title: `${p.kind} (${p.status})`, text: p.kind.slice(0, 1) });
    }));
}

function threadCard(ctx, t) {
  const work = t.work;
  const title = t.awaiting && t.awaiting.id !== work?.id ? t.awaiting : work;
  const kind = t.awaiting && t.posts.find((p) => p.id === t.awaiting.id)?.kind;
  return el('article', { class: 'card' + (t.state === 'waiting' && t.person ? ' is-you' : '') },
    el('div', { class: 'card-top' },
      el('span', { class: 'thread-name', text: t.thread }),
      el('span', { class: 'grow' }),
      stateTag(t)),
    el('a', { class: 'card-title', href: ctx.href({ thread: t.thread }), text: title ? title.title : t.thread }),
    el('div', { class: 'card-meta' },
      kind ? kindChip(kind, 'waiting') : null,
      work && title !== work ? el('span', { class: 'dim', text: 'work: ' + work.title }) : null,
      el('span', { class: 'grow' }),
      steps(t),
      work?.assignee ? who(work.assignee) : null));
}

function threadsSection(ctx, threads) {
  const active = threads.filter((t) => t.state !== 'closed');
  const shown = threadsOpen ? active : active.slice(0, THREADS_LIMIT);
  const rest = active.length - shown.length;
  return section('now-threads', 'Agents at work', active.length,
    'One card per thread with something unfinished. The squares are its reports so far.',
    active.length ? el('div', { class: 'list' }, shown.map((t) => threadCard(ctx, t))) : el('p', { class: 'empty', text: 'Nothing at work.' }),
    rest > 0 ? el('p', { class: 'more' }, el('button', {
      type: 'button', class: 'ghost', text: `Show ${rest} more`,
      onclick: () => { threadsOpen = true; render(ctx); },
    })) : null);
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
  const { threads } = await api('/api/threads');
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
    others(ctx, board));
  mark(ctx.state.item);
}

export function mark(id) {
  for (const c of document.querySelectorAll('#now .card[data-id]')) {
    c.classList.toggle('is-current', Number(c.dataset.id) === id);
  }
}
