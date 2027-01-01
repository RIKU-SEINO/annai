import "@typespec/http";
import "@typespec/openapi";
import "./navigator.tsp";

using Http;

/** ブラウザ側（core）と annai API のやり取り。何を返すかは docs/design/api.md で決める */
@service(#{ title: "annai API" })
namespace Annai;

/** 次の操作の種類。finish と unable で Run が終わる */
enum ActionType {
  click,
  input,
  back,
  /** 利用者に操作を頼む。代行のときも annai は操作しない。利用者が終えたら続ける */
  request,
  /** 利用者に質問する。答えを受けたら続ける */
  ask,
  /** 目的を達成した。手続きが終わったか、知りたい情報に答えた */
  finish,
  /** このサイトでは目的を達成できない */
  unable,
}

/** 前の操作の結果 */
enum StepResult {
  /** 操作した。request なら利用者が終えた、ask なら答えた */
  done,
  /** 示した操作がされなかった */
  skipped,
  /** 代行した操作が効かなかった */
  failed,
}

/** 画面。入力欄の値は含まない */
model Page {
  /** オリジンとパス。クエリとフラグメントは含まない */
  @maxLength(2048)
  url: string;

  @maxLength(200)
  title: string;

  /** 読み取り方とそのバージョン（例：page-agent/1） */
  format: string;

  /** 読み取った画面の構造。上限を超えると 413 を返す */
  @maxLength(100000)
  content: string;
}

/** 次の1操作 */
model Action {
  type: ActionType;

  /** 操作する要素の番号。click と input では必ず入り、request では示せる要素があるときだけ入る */
  target?: int32;

  /** 入力する内容。input のときだけ入る */
  @maxLength(500)
  value?: string;

  /** 操作を表す短い文言。押す場所の横とパネルに出す。click と input では入り、request では入ることがある */
  @maxLength(100)
  label?: string;

  /** パネルの中に出す説明。request では頼むこと、ask では質問 */
  @maxLength(1000)
  message: string;

  /** 質問の選択肢。ask のときだけ、2〜4つ入る */
  @minItems(2)
  @maxItems(4)
  options?: Option[];
}

/** 質問の選択肢 */
model Option {
  @maxLength(100)
  label: string;

  /** 選択肢の補足。ないときは入らない */
  @maxLength(200)
  description?: string;
}

/** ask への利用者の答え。option と text のどちらか1つだけを入れる */
model Answer {
  /** 選んだ選択肢の番号（0 から） */
  option?: int32;

  /** 自由に書いた答え */
  @maxLength(500)
  text?: string;
}

model StartRunRequest {
  @maxLength(500)
  goal: string;
  page: Page;
}

model ContinueRunRequest {
  result: StepResult;

  /** 前の操作が ask のときだけ入れられる */
  answer?: Answer;

  page: Page;
}

model RunResponse {
  @format("uuid") run_id: string;
  action: Action;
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

  /** 前の操作の結果と新しい画面を受け取り、次の操作を返す */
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
