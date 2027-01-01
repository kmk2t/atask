// The words of the Map view, in English and Japanese. Names from the database
// and config.toml (labels, statuses, assignees) are shown as they are.
const n1 = (n, one, many = one + 's') => `${n.toLocaleString('en')} ${n === 1 ? one : many}`;

const WORDS = {
  en: {
    title: 'Map',
    back: '‹ Map',
    search: 'Search the map',
    other: '日本語',
    otherLabel: 'この画面を日本語にする',
    summary: 'Summary',
    sub: (items, threads) => `${n1(items, 'unfinished item')} · ${n1(threads, 'thread')}`,
    all: 'All items',
    allSub: 'Everything unfinished',
    finished7: 'finished in 7 days',
    unfinished: 'unfinished',
    moving: 'moving now',
    movingHint: 'In progress, changed within the last hour and not waiting for anything',
    people: 'People',
    peopleDoes: 'Do or answer what agents cannot',
    waitingHere: (n) => `${n1(n, 'item')} waiting for a person`,
    noneWaiting: 'Nothing waits for a person',
    perDay: (list) => `Items finished per day, oldest first: ${list}`,
    today: 'Today',
    weekday: 'en',
    who: 'Who has the items',
    nobody: 'Nobody yet',
    nobodyDoes: 'Not handed out',
    parked: 'Put aside',
    parkedDoes: 'Not now, or waiting for another item',
    coordinator: 'Coordinator',
    agent: 'Agent',
    areas: 'Labels',
    groupBy: 'Label group',
    noLabel: 'No label',
    noGroup: (g) => `No ${g}`,
    items: (n) => n1(n, 'item'),
    more: 'Show all',
    moreSub: (n) => `${n} more`,
    fewer: 'Show fewer',
    kinds: 'Other labels',
    nothing: 'Nothing here',
    empty: 'No unfinished item.',
    showMore: (n, rest) => `Show ${n} more of ${rest}`,
    lanes: {
      later: ['Not started', 'Put aside, or open with nobody'],
      held: ['With the coordinator', 'Open items a coordinator holds: to hand out or to decide'],
      progress: ['In progress', 'Open items an agent is working on'],
      answers: ['Waiting for an answer', 'An agent, or nobody yet, has to answer or check'],
      people: ['Waiting for people', 'A person has to do or answer it'],
      finished: ['Finished', 'Done in the last 7 days, without session reports'],
    },
    count: {
      progress: (n, moving) => `${n} in progress${moving ? ` (${moving} moving)` : ''}`,
      answers: (n) => `${n} to answer`,
      people: (n) => `${n} for people`,
      held: (n) => `${n} with the coordinator`,
      later: (n) => `${n} not started`,
    },
    laneChoice: 'Column',
    noOne: 'nobody',
    ago: (t) => `${t} ago`,
    units: ['m', 'h', 'd'],
    isMoving: (t) => `Moving · ${t} ago`,
    isQuiet: (t) => `Quiet for ${t}`,
    isStuck: (what, who, t) => `Waits for ${who || 'an answer'}${what ? ` (${what})` : ''} · ${t}`,
    lastPost: (k) => `last report: ${k}`,
    toDo: (t) => `To do · for ${t}`,
    toAnswer: (t) => `To answer · for ${t}`,
    toCheck: (t) => `To check · for ${t}`,
    held: (t) => `On hand · for ${t}`,
    notTaken: (t) => `Nobody has it · for ${t}`,
    aside: (s, t) => `${s} · for ${t}`,
    done: (t) => `Finished ${t} ago`,
    since: (t) => `since ${t}`,
    blocked: (refs) => `Blocked by ${refs}`,
    partOf: (r) => `part of ${r}`,
    children: (done, total) => `${done} of ${total} done`,
  },
  ja: {
    title: '地図',
    back: '‹ 地図',
    search: '地図の中を探す',
    other: 'English',
    otherLabel: 'Show this view in English',
    summary: 'まとめ',
    sub: (items, threads) => `終わっていない項目 ${items} 件 · thread ${threads} 本`,
    all: 'すべての項目',
    allSub: '終わっていないもの全部',
    finished7: '7 日で終わった',
    unfinished: '終わっていない',
    moving: 'いま動いている',
    movingHint: '進行中で、1 時間以内に動きがあり、何も待っていないもの',
    people: '人',
    peopleDoes: 'エージェントにできないことをする・答える',
    waitingHere: (n) => `${n} 件が人の番`,
    noneWaiting: '人の番のものは無い',
    perDay: (list) => `日ごとの終わった件数（古い順）: ${list}`,
    today: '今日',
    weekday: 'ja',
    who: 'だれが持っているか',
    nobody: 'まだだれも',
    nobodyDoes: 'これから渡すもの',
    parked: '置いてあるもの',
    parkedDoes: '今はやらない、ほかを待っている',
    coordinator: 'まとめ役',
    agent: 'エージェント',
    areas: 'ラベル',
    groupBy: 'ラベルの組',
    noLabel: 'ラベルなし',
    noGroup: (g) => `${g} なし`,
    items: (n) => `${n} 件`,
    more: 'すべて見る',
    moreSub: (n) => `あと ${n}`,
    fewer: '減らす',
    kinds: 'ほかのラベル',
    nothing: '何も無い',
    empty: '終わっていない項目は無い。',
    showMore: (n, rest) => `残り ${rest} 件のうち ${n} 件を出す`,
    lanes: {
      later: ['着手前', '置いてあるものと、だれも持っていないもの'],
      held: ['まとめ役の手元', 'まとめ役が持つもの（これから渡す・決める）'],
      progress: ['進行中', 'エージェントが作業しているもの'],
      answers: ['返事・確認待ち', 'エージェント（か、まだだれも）が答える・確かめるもの'],
      people: ['人の番', '人がする・答えるもの'],
      finished: ['終わった', 'この 7 日で終わったもの（作業の報告は除く）'],
    },
    count: {
      progress: (n, moving) => `進行中 ${n}${moving ? `（動いている ${moving}）` : ''}`,
      answers: (n) => `返事待ち ${n}`,
      people: (n) => `人の番 ${n}`,
      held: (n) => `まとめ役 ${n}`,
      later: (n) => `着手前 ${n}`,
    },
    laneChoice: '列',
    noOne: 'だれも',
    ago: (t) => `${t}前`,
    units: ['分', '時間', '日'],
    isMoving: (t) => `動いている · ${t}前`,
    isQuiet: (t) => `${t}動きなし`,
    isStuck: (what, who, t) => `${who ? `${who} の` : ''}返事待ち${what ? `（${what}）` : ''} · ${t}`,
    lastPost: (k) => `最後の報告: ${k}`,
    toDo: (t) => `することがある · ${t}前から`,
    toAnswer: (t) => `返事を待っている · ${t}前から`,
    toCheck: (t) => `確認を待っている · ${t}前から`,
    held: (t) => `手元にある · ${t}前から`,
    notTaken: (t) => `だれも持っていない · ${t}前から`,
    aside: (s, t) => `${s} · ${t}前から`,
    done: (t) => `${t}前に終わった`,
    since: (t) => `${t} から`,
    blocked: (refs) => `${refs} を待つ`,
    partOf: (r) => `${r} の一部`,
    children: (done, total) => `${total} 件のうち ${done} 件完了`,
  },
};

const KEY = 'atask-map-lang';

function stored() {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

let lang = stored() || (navigator.language.toLowerCase().startsWith('ja') ? 'ja' : 'en');
if (!(lang in WORDS)) lang = 'en';

export const words = () => WORDS[lang];
export const language = () => lang;

export function switchLanguage() {
  lang = lang === 'ja' ? 'en' : 'ja';
  try {
    localStorage.setItem(KEY, lang);
  } catch {
    // kept for this page only
  }
}

export function span(iso) {
  const min = Math.max(0, Math.floor((Date.now() - new Date(iso)) / 60000));
  const [m, h, d] = words().units;
  const text = (n, u) => (lang === 'ja' ? `${n} ${u}` : `${n}${u}`);
  if (min < 60) return text(min, m);
  if (min < 48 * 60) return text(Math.floor(min / 60), h);
  return text(Math.floor(min / 1440), d);
}
