package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler/oapi"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
)

// retryDetail は、待ってから送り直してほしいときの detail を表す。
const retryDetail = "しばらく待ってから、もう一度お試しください。"

// defaultRetryAfter は、待つ時間がわからない busy に付ける Retry-After の時間を表す。
const defaultRetryAfter = 5 * time.Second

// problem は、RFC 9457 のエラーの返答を表す。
type problem struct {
	body oapi.ProblemDetails
	// retryAfter は、Retry-After ヘッダーに入れる時間を表す。
	retryAfter time.Duration
}

var (
	_ oapi.RunsStartRunResponseObject    = problem{}
	_ oapi.RunsContinueRunResponseObject = problem{}
)

// newProblem は、problem を生成する。
func newProblem(status int32, name, title, detail string) problem {
	p := problem{body: oapi.ProblemDetails{Type: "/problems/" + name, Title: title, Status: status}}
	if detail != "" {
		p.body.Detail = &detail
	}
	return p
}

// invalidRequestProblem は、リクエストの形式の誤りを表す problem を返す。
func invalidRequestProblem() problem {
	return newProblem(http.StatusBadRequest, "invalid-request", "リクエストの形式が正しくありません", "")
}

// tooLargeTitle と tooLargeDetail は、画面の内容が大きすぎるときの title と detail を表す。
const (
	tooLargeTitle  = "画面の内容が大きすぎます"
	tooLargeDetail = "この画面は案内できません。表示する範囲を減らすか、別の画面でお試しください。"
)

// requestTooLargeProblem は、本文が上限を超えたことを表す problem を返す。
func requestTooLargeProblem() problem {
	return newProblem(http.StatusRequestEntityTooLarge, "request-too-large", tooLargeTitle, tooLargeDetail)
}

// runNotFoundProblem は、Run が見つからないときの problem を返す。
func runNotFoundProblem() problem {
	return newProblem(http.StatusNotFound, "run-not-found", "案内が見つかりません", "有効期限が切れたか、存在しない案内です。もう一度開始してください。")
}

// notFoundProblem は、パスに当たるエンドポイントがないときの problem を返す。
func notFoundProblem() problem {
	return newProblem(http.StatusNotFound, "not-found", "ページが見つかりません", "")
}

// methodNotAllowedProblem は、パスに当たるエンドポイントがそのメソッドを受け付けないときの problem を返す。
func methodNotAllowedProblem() problem {
	return newProblem(http.StatusMethodNotAllowed, "method-not-allowed", "この操作はできません", "")
}

// internalProblem は、サーバーの誤りを表す problem を返す。
func internalProblem() problem {
	return newProblem(http.StatusInternalServerError, "internal", "サーバーでエラーが発生しました", retryDetail)
}

// toProblem は、err に対応する problem を返す。
func toProblem(err error) problem {
	switch {
	case errors.Is(err, run.ErrInvalidInput):
		return invalidRequestProblem()
	case errors.Is(err, run.ErrTooLarge):
		return newProblem(http.StatusRequestEntityTooLarge, "page-too-large", tooLargeTitle, tooLargeDetail)
	case errors.Is(err, run.ErrNotFound):
		return runNotFoundProblem()
	case errors.Is(err, run.ErrConflict):
		return newProblem(http.StatusConflict, "run-conflict", "同じ案内が同時に更新されました", retryDetail)
	case errors.Is(err, run.ErrRunEnded):
		return newProblem(http.StatusConflict, "run-ended", "この案内は終わっています", "もう一度開始してください。")
	case errors.Is(err, run.ErrLimitExceeded):
		return newProblem(http.StatusTooManyRequests, "limit-exceeded", "利用上限を超えました", "1つの案内で進められる手順の上限に達しました。もう一度開始してください。")
	case errors.Is(err, run.ErrTargetNotOnPage), errors.Is(err, run.ErrInvalidAction):
		return newProblem(http.StatusBadGateway, "invalid-answer", "次の操作を決定できませんでした", retryDetail)
	}
	if busy, ok := errors.AsType[*run.BusyError](err); ok {
		return busyProblem(busy.RetryAfter)
	}
	if errors.Is(err, run.ErrNavigatorUnavailable) {
		return newProblem(http.StatusServiceUnavailable, "unavailable", "現在利用できません", "")
	}
	return internalProblem()
}

// busyProblem は、retryAfter だけ待ってほしいときの problem を返す。
func busyProblem(retryAfter time.Duration) problem {
	p := newProblem(http.StatusServiceUnavailable, "busy", "混み合っています", retryDetail)
	p.retryAfter = retryAfter
	if p.retryAfter <= 0 {
		p.retryAfter = defaultRetryAfter
	}
	return p
}

// failureProblem は、再送の扱いで処理に渡さなかった理由 f に対応する problem を返す。
func failureProblem(f idempotency.Failure) problem {
	switch f {
	case idempotency.FailureKeyMissing:
		return newProblem(http.StatusBadRequest, "idempotency-key-missing", "リクエストを識別できません", "")
	case idempotency.FailureKeyInvalid:
		return newProblem(http.StatusBadRequest, "idempotency-key-invalid", "リクエストを識別できません", "")
	case idempotency.FailureBodyInvalid:
		return invalidRequestProblem()
	case idempotency.FailureBodyTooLarge:
		return requestTooLargeProblem()
	case idempotency.FailureInProgress:
		return newProblem(http.StatusConflict, "request-in-progress", "同じリクエストを処理中です", retryDetail)
	case idempotency.FailureMismatch:
		return newProblem(http.StatusUnprocessableEntity, "idempotency-key-reused", "同じ識別子で異なるリクエストが送信されました", "")
	default:
		return internalProblem()
	}
}

// writeFailure は、再送の扱いで処理に渡さなかった理由 f を、problem として書き出す。
func writeFailure(w http.ResponseWriter, r *http.Request, f idempotency.Failure) {
	p := failureProblem(f)
	logFailure(r.Context(), p, nil)
	_ = writeProblem(w, p)
}

// detailedError は、ログに出す値を持つエラーを表す。
type detailedError interface {
	error
	slog.LogValuer
}

// errorResponse は、err に対応する problem を返し、失敗をログに出す。
func errorResponse(ctx context.Context, err error) problem {
	p := toProblem(err)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		p = busyProblem(p.retryAfter)
	}
	logFailure(ctx, p, err, slog.String("error", err.Error()))
	return p
}

// logFailure は、p を返す失敗を、利用者の誤りは Info、サーバーの誤りは Error でログに出す。
// err はログの水準と詳細を決めるためだけに使い、文は attrs で渡したときだけ出す。
func logFailure(ctx context.Context, p problem, err error, attrs ...slog.Attr) {
	level := slog.LevelInfo
	// 利用者が待たずに切ったリクエストは、サーバーの誤りではないので Error にしない。
	if p.body.Status >= http.StatusInternalServerError && !errors.Is(err, context.Canceled) {
		level = slog.LevelError
	}
	attrs = append([]slog.Attr{slog.Int("status", int(p.body.Status)), slog.String("type", p.body.Type)}, attrs...)
	if detail, ok := errors.AsType[detailedError](err); ok {
		attrs = append(attrs, slog.Any("detail", detail))
	}
	slog.LogAttrs(ctx, level, "request failed", attrs...)
}

// VisitRunsStartRunResponse は、p を POST /runs の返答として書き出す。
func (p problem) VisitRunsStartRunResponse(w http.ResponseWriter) error {
	return writeProblem(w, p)
}

// VisitRunsContinueRunResponse は、p を POST /runs/{run_id}/steps の返答として書き出す。
func (p problem) VisitRunsContinueRunResponse(w http.ResponseWriter) error {
	return writeProblem(w, p)
}

// writeProblem は、p を application/problem+json で書き出す。
func writeProblem(w http.ResponseWriter, p problem) error {
	w.Header().Set("Content-Type", "application/problem+json")
	if p.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(p.retryAfter)))
	}
	w.WriteHeader(int(p.body.Status))
	return json.NewEncoder(w).Encode(p.body)
}

// retryAfterSeconds は、d を Retry-After の秒数に変えて返す。
func retryAfterSeconds(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}
