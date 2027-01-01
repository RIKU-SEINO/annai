import "@typespec/http";
import "@typespec/openapi";
import "./navigator.tsp";

using Http;

/** ブラウザ側（core）と annai API の間の API。レスポンスの仕様は docs/design/api.md で定義する */
@service(#{ title: "annai API" })
namespace Annai;

/** 次の操作の種類。どの種類でも Run は終了しない */
enum ActionType {
  /** 元に戻せる操作を、annai が利用者の承認なしに実行する */
  operate,
  /** annai が自動で操作すべきでない操作を、利用者に依頼する */
  request,
  /** 利用者に質問する */
  ask,
  /** 目的について結果を伝え、次の目的を待つ */
  finish,
}

/** annai がページに対して実行する操作の種類 */
enum OperationKind {
  /** 要素をクリックする */
  click,
  /** 要素の値を value にする */
  input,
  /** ブラウザの履歴で前のページに戻る */
  back,
  /** ブラウザの履歴で次のページに進む */
  forward,
}

/** finish で伝える結果 */
enum Outcome {
  /** 目的を達成した */
  achieved,
  /** 目的の一部のみを達成した */
  `partially-achieved`,
  /** 目的を達成できない。原因は reason で表す */
  unachievable,
}

/** 目的の全体か一部を達成できなかった原因 */
enum Reason {
  /** サイトが、その手続きを受け付けていない */
  `not-offered`,
  /** 条件により、利用者はその手続きができない */
  `not-eligible`,
  /** 探索しても、目的のページが見つからない */
  `not-found`,
  /** 目的の文から、何をすればよいかを決められない */
  `unclear-goal`,
  /** 目的が、開いているサイトと関係がない */
  `unrelated-goal`,
  /** 目的が、不正や規約の違反に該当する */
  prohibited,
  /** 原因を1つに決められない */
  `unknown`,
}

/** 前の応答の後に起きた出来事の種類 */
enum EventType {
  /** annai が operate を実行した */
  operated,
  /** 利用者が「この操作を中止」を押した */
  cancelled,
  /** annai の操作以外で、組み立て直す条件に当てはまるページの変化を検知した */
  changed,
  /** 利用者が「完了」を押した */
  completed,
  /** 利用者が「この操作をスキップ」か「この質問をスキップ」を押した */
  skipped,
  /** 利用者が質問に回答した */
  answered,
  /** 利用者が新しい目的を送った */
  goal,
}

/** 画面。入力欄の値は含まない */
model Page {
  /** オリジンとパス。クエリとフラグメントは含まない */
  @maxLength(2048)
  url: string;

  @maxLength(200)
  title: string;

  /** 取得形式とそのバージョン（例：page-agent/1） */
  format: string;

  /** 取得した画面の構造。上限を超えると 413 を返す */
  @maxLength(100000)
  content: string;
}

/** annai がページに対して実行する操作 */
model Operation {
  kind: OperationKind;

  /** 操作する要素のインデックス。click と input のときのみ含む */
  target?: int32;

  /** 入力する内容。input のときのみ含む */
  @maxLength(500)
  value?: string;
}

/** 次の1つの操作 */
model Action {
  type: ActionType;

  /** 実行する操作。operate のときのみ含む */
  operation?: Operation;

  /** 元に戻せない操作のため、実行する前に利用者に確認するか。operate のときのみ含む */
  confirm?: boolean;

  /** 枠で囲む要素のインデックス。request のときのみ、囲む要素があれば含む */
  @maxItems(20)
  targets?: int32[];

  /** 操作を表す短い文言。操作の行に表示する。operate では含み、request では含むことがある */
  @maxLength(100)
  label?: string;

  /** パネルに表示する説明。request では依頼の内容を、ask では質問を、finish では結果を書く */
  @maxLength(1000)
  message: string;

  /** 質問の選択肢。ask のときのみ、2〜4つ含む */
  @minItems(2)
  @maxItems(4)
  options?: Option[];

  /** 伝える結果。finish のときのみ含む */
  outcome?: Outcome;

  /** 目的の全体か一部を達成できなかった原因。outcome が partially-achieved か unachievable のときのみ含む */
  reason?: Reason;
}

/** 質問の選択肢 */
model Option {
  @maxLength(100)
  label: string;

  /** 選択肢の補足。補足がないときは含まない */
  @maxLength(200)
  description?: string;
}

/** ask への利用者の回答。option と text のどちらか1つのみを含める */
model Answer {
  /** 選んだ選択肢の番号（0 から） */
  option?: int32;

  /** 自由記述の回答 */
  @maxLength(500)
  text?: string;
}

model StartRunRequest {
  @maxLength(500)
  goal: string;
  page: Page;
}

/** 前の応答の後に起きた出来事 */
model Event {
  type: EventType;

  /** 操作に成功したか。operated のときのみ含める */
  succeeded?: boolean;

  /** 質問への回答。answered のときのみ含める */
  answer?: Answer;

  /** 新しい目的。goal のときのみ含める */
  @maxLength(500)
  goal?: string;
}

model ContinueRunRequest {
  /** クライアントが最後に表示したステップの番号（1 から） */
  base_step: int32;

  event: Event;
  page: Page;
}

model RunResponse {
  @format("uuid") run_id: string;

  /** この応答のステップの番号（1 から）。次に続けるときの base_step に使う */
  step: int32;

  action: Action;

  /** 前の依頼が済んだと判断したか。最後に表示した操作が request のときのみ含む */
  previous_done?: boolean;
}

/** RFC 9457 の本文 */
model ProblemDetails {
  type: string;
  title: string;
  status: int32;
  detail?: string;
}

@error
model BadRequest {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model NotFound {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model Conflict {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model ContentTooLarge {
  @statusCode statusCode: 413;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model UnprocessableContent {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model TooManyRequests {
  @statusCode statusCode: 429;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model BadGateway {
  @statusCode statusCode: 502;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

@error
model ServiceUnavailable {
  @statusCode statusCode: 503;
  @header contentType: "application/problem+json";
  @header("Retry-After") retryAfter?: int32;
  @body body: ProblemDetails;
}

@error
model InternalServerError {
  @statusCode statusCode: 500;
  @header contentType: "application/problem+json";
  @body body: ProblemDetails;
}

alias Problems = BadRequest | NotFound | Conflict | ContentTooLarge | UnprocessableContent | TooManyRequests | BadGateway | ServiceUnavailable | InternalServerError;

@route("/runs")
interface Runs {
  /** Run を開始し、最初の操作を返す */
  @post
  startRun(
    @header("Idempotency-Key") @format("uuid") idempotencyKey: string,
    @body body: StartRunRequest,
  ): {
    @statusCode statusCode: 200;
    @body body: RunResponse;
  } | Problems;

  /** 前の応答の後に起きた出来事と新しい画面を受け取り、次の操作を返す */
  @post
  @route("/{run_id}/steps")
  continueRun(
    @path @format("uuid") run_id: string,
    @header("Idempotency-Key") @format("uuid") idempotencyKey: string,
    @body body: ContinueRunRequest,
  ): {
    @statusCode statusCode: 200;
    @body body: RunResponse;
  } | Problems;
}
