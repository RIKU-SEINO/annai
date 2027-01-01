import "@typespec/http";
import "@typespec/openapi";
import "./navigator.tsp";

using Http;

/** ブラウザ側（core）と annai API の間の API。レスポンスの仕様は docs/design/api.md で定義する */
@service(#{ title: "annai API" })
namespace Annai;

/** 次の操作の種類。finish と unable で Run が終了する */
enum ActionType {
  click,
  input,
  back,
  /** 利用者に操作を依頼する。代行の実行モードであっても annai は操作しない。利用者が操作を完了すると続ける */
  request,
  /** 利用者に質問する。回答を受け取ると続ける */
  ask,
  /** 目的を達成した。手続きが完了したか、利用者が知りたい情報に回答した */
  finish,
  /** このサイトでは目的を達成できない */
  unable,
}

/** 前の操作の結果 */
enum StepResult {
  /** 操作を完了した。request では利用者が操作を完了し、ask では利用者が回答した */
  done,
  /** 提示した操作を利用者が実行しなかった */
  skipped,
  /** 代行した操作が失敗した */
  failed,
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

/** 次の1つの操作 */
model Action {
  type: ActionType;

  /** 操作する要素のインデックス。click と input では必須で、request ではハイライトできる要素があるときのみ含む */
  target?: int32;

  /** 入力する内容。input のときのみ含む */
  @maxLength(500)
  value?: string;

  /** 操作を表す短い文言。ハイライトした要素の横とパネルに表示する。click と input では含み、request では含むことがある */
  @maxLength(100)
  label?: string;

  /** パネルに表示する説明。request では依頼の内容を、ask では質問を書く */
  @maxLength(1000)
  message: string;

  /** 質問の選択肢。ask のときのみ、2〜4つ含む */
  @minItems(2)
  @maxItems(4)
  options?: Option[];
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

model ContinueRunRequest {
  result: StepResult;

  /** 前の操作が ask のときのみ含められる */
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
