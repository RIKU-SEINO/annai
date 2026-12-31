import type { ActionType } from "#/model/action.ts";
import type { Problem } from "#/model/run-state.ts";
import type { CardStatus } from "#/model/timeline.ts";

// messages は、annai が出す固定の文言を表す。
export const messages = {
  title: "annai",
  timeline: "annai とのやりとり",
  welcome: "このサイトでやりたいことを教えてください",
  you: "あなた",
  goalLabel: "やりたいこと",
  goalPlaceholder: "",
  answerLabel: "答え",
  answerPlaceholder: "答えを書く（選択肢を押しても答えられます）",
  composerOff: "いまは入力できません",
  send: "送る",
  sending: "考えています",
  delegate: "代わりに操作する",
  back: "前の画面に戻る",
  done: "終わった",
  skip: "飛ばす",
  close: "閉じる",
  restart: "始め直す",
  startOver: "もう一度始める",
  retry: "もう一度送る",
  unexpected: "うまく動きませんでした",
  dragHandle: "つかんでパネルを動かす",
  resizeHandle: "つかんでパネルの大きさを変える",
  collapse: "畳む",
  expand: "開く",
} as const;

// cardTitles は、短い文言がない操作を、タイムラインに出すときの見出しを表す。
export const cardTitles: Readonly<Record<ActionType, string>> = {
  click: "示した場所を押す",
  input: "示した欄に入力する",
  back: "前の画面に戻る",
  request: "あなたが操作する",
  ask: "質問に答える",
  finish: "案内を終える",
  unable: "案内をやめる",
};

// statusLabels は、タイムラインの操作の進み具合ごとに、画面読み上げに渡す文言を表す。
export const statusLabels: Readonly<Record<CardStatus, string>> = {
  current: "いまの手順",
  done: "完了",
  skipped: "飛ばした",
  failed: "うまくいかなかった",
};

// problemMessages は、Run が止まった理由ごとに、利用者に見せる文言を表す。
export const problemMessages: Readonly<Record<Problem, string>> = {
  "not-found": "案内が終わりました。始め直してください",
  conflict: "うまく動きませんでした",
  retryable: "案内できませんでした",
  "too-large": "この画面では案内できません",
  limit: "利用の上限を超えました。始め直してください",
  busy: "混み合っています。しばらくしてから送ってください",
  unavailable: "いまは使えません",
  network: "通信できません",
  unexpected: "うまく動きませんでした",
};

// statusSymbols は、タイムラインの操作の進み具合ごとに、行の頭に出す記号を表す。
export const statusSymbols: Readonly<Record<CardStatus, string>> = {
  current: "●",
  done: "✓",
  skipped: "–",
  failed: "!",
};
