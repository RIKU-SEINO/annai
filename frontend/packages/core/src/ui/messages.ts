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
  send: "送信",
  stop: "停止",
  stopped: "停止しました",
  sending: "考えています",
  done: "完了",
  approve: "許可する",
  deny: "拒否する",
  skipOperation: "この操作をスキップ",
  skipQuestion: "この質問をスキップ",
  cancel: "この操作を中止",
  irreversible: "元に戻せない操作のおそれがあります。内容を確かめてから、許可するかを選んでください。",
  close: "閉じる",
  restart: "最初からやり直す",
  retry: "再試行",
  cursor: "annai",
  dragHandle: "つかんでパネルを動かす",
  resizeHandle: "つかんでパネルの大きさを変える",
  collapse: "畳む",
  expand: "開く",
} as const;

// cardTitles は、短い文言がない操作を、タイムラインに出すときの見出しを表す。
export const cardTitles: Readonly<Record<ActionType, string>> = {
  operate: "annai が操作する",
  request: "あなたが操作する",
  ask: "質問に答える",
  finish: "結果を伝える",
};

// statusLabels は、タイムラインの操作の状態ごとに、画面読み上げに渡す文言を表す。
export const statusLabels: Readonly<Record<CardStatus, string>> = {
  current: "実行中",
  waiting: "確認中",
  done: "完了",
  skipped: "スキップ",
  failed: "失敗",
};

// statusSymbols は、タイムラインの操作の状態ごとに、行の頭に出す記号を表す。
export const statusSymbols: Readonly<Record<CardStatus, string>> = {
  current: "●",
  waiting: "●",
  done: "✓",
  skipped: "–",
  failed: "!",
};

// problemMessages は、Run が止まった理由ごとに、利用者に見せる文言を表す。
export const problemMessages: Readonly<Record<Problem, string>> = {
  "not-found": "有効期限が切れました。最初からやり直してください",
  conflict: "エラーが発生しました。もう一度お試しください",
  retryable: "エラーが発生しました。もう一度お試しください",
  "too-large": "このページには対応していません",
  limit: "利用上限に達しました。最初からやり直してください",
  busy: "混み合っています。しばらくしてからもう一度お試しください",
  unavailable: "現在ご利用いただけません",
  network: "通信エラーが発生しました。接続を確認して、もう一度お試しください",
  unexpected: "エラーが発生しました。もう一度お試しください",
};
