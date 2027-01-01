package idempotency

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// HeaderName は、クライアントが付けるヘッダーの名前を表す。
const HeaderName = "Idempotency-Key"

// Failure は、ミドルウェアがリクエストを処理に渡さなかった理由を表す。
type Failure int

const (
	// FailureKeyMissing は、キーがないことを表す。
	FailureKeyMissing Failure = iota
	// FailureKeyInvalid は、キーが UUID の形でないことを表す。
	FailureKeyInvalid
	// FailureBodyInvalid は、本文を読み込めないことを表す。
	FailureBodyInvalid
	// FailureBodyTooLarge は、本文が http.MaxBytesReader の上限を超えたことを表す。
	FailureBodyTooLarge
	// FailureInProgress は、同じキーの処理がまだ完了していないことを表す。
	FailureInProgress
	// FailureMismatch は、同じキーで本文が違うことを表す。
	FailureMismatch
	// FailureInternal は、保存先のエラーで、処理を開始できないことを表す。
	FailureInternal
)

// Options は、Middleware の設定を表す。
type Options struct {
	// Now は、現在時刻を返す。
	Now func() time.Time
	// LockTTL は、ロックの有効期限を表す。
	LockTTL time.Duration
	// ResponseTTL は、保存した返答を削除するまでの時間を表す。
	ResponseTTL time.Duration
	// WriteError は、Failure を返答として書き込む。
	// 省略できない。
	WriteError func(w http.ResponseWriter, r *http.Request, f Failure)
}

// settleTimeout は、ロックの後処理（Complete か Release）のタイムアウトを表す。
const settleTimeout = 5 * time.Second

// Middleware は、POST のリクエストに Idempotency-Key ヘッダーを必須にし、再送には保存した返答を返すミドルウェアを生成する。
// 本文をすべてメモリに読み込むため、呼び出し側が http.MaxBytesReader で上限を設定する。
func Middleware(store Store, opts Options) func(http.Handler) http.Handler {
	opts = withDefaults(opts)
	writeError := opts.WriteError
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}
			key, failure, ok := readKey(r)
			if !ok {
				writeError(w, r, failure)
				return
			}
			body, failure, ok := readBody(r)
			if !ok {
				writeError(w, r, failure)
				return
			}
			now := opts.Now()
			lock := Lock{Token: rand.Text(), Until: now.Add(opts.LockTTL)}
			key = scopedKey(r, key)
			outcome, err := store.Begin(r.Context(), key, requestHash(body), lock, now)
			if err != nil {
				slog.ErrorContext(r.Context(), "idempotency begin failed", "error", err)
				writeError(w, r, FailureInternal)
				return
			}
			switch outcome.State {
			case Replay:
				replay(w, outcome.Response)
			case InProgress:
				writeError(w, r, FailureInProgress)
			case Mismatch:
				writeError(w, r, FailureMismatch)
			case Started:
				process(w, r, next, store, opts, key, lock.Token)
			}
		})
	}
}

// withDefaults は、Now の既定値を設定した opts を返す。
// 構築の誤りを起動時に検出するため、必須の設定がないときは panic する。
func withDefaults(opts Options) Options {
	if opts.WriteError == nil {
		panic("idempotency: WriteError is required")
	}
	if opts.LockTTL <= 0 || opts.ResponseTTL <= 0 {
		panic("idempotency: LockTTL and ResponseTTL must be positive")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return opts
}

// readKey は、Idempotency-Key ヘッダーのキーを返す。
func readKey(r *http.Request) (string, Failure, bool) {
	key := r.Header.Get(HeaderName)
	switch {
	case key == "":
		return "", FailureKeyMissing, false
	case !isUUID(key):
		return "", FailureKeyInvalid, false
	default:
		return key, 0, true
	}
}

// readBody は、本文を返す。
func readBody(r *http.Request) ([]byte, Failure, bool) {
	body, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, FailureBodyTooLarge, false
	}
	if err != nil {
		return nil, FailureBodyInvalid, false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, 0, true
}

// replay は、保存した返答 resp を書き込む。
func replay(w http.ResponseWriter, resp Response) {
	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	_, _ = w.Write(resp.Body)
}

// process は、next にリクエストを処理させ、結果に応じてロックの後処理をする。
func process(w http.ResponseWriter, r *http.Request, next http.Handler, store Store, opts Options, key, token string) {
	rec := &recorder{ResponseWriter: w, status: http.StatusOK}
	defer func() {
		if v := recover(); v != nil {
			release(r.Context(), store, key, token)
			panic(v)
		}
	}()
	next.ServeHTTP(rec, r)
	if rec.status < http.StatusOK || rec.status >= http.StatusMultipleChoices {
		release(r.Context(), store, key, token)
		return
	}
	resp := Response{Status: rec.status, ContentType: rec.contentType, Body: rec.body.Bytes()}
	complete(r.Context(), store, key, token, resp, opts.Now().Add(opts.ResponseTTL))
}

// complete は、成功した返答 resp を保存する。
func complete(ctx context.Context, store Store, key, token string, resp Response, expiresAt time.Time) {
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	err := store.Complete(settleCtx, key, token, resp, expiresAt)
	logSettleError(ctx, "idempotency complete failed", err)
}

// release は、ロックを解放する。
func release(ctx context.Context, store Store, key, token string) {
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	err := store.Release(settleCtx, key, token)
	logSettleError(ctx, "idempotency release failed", err)
}

// logSettleError は、ロックの後処理のエラー err をログに出力する。
func logSettleError(ctx context.Context, msg string, err error) {
	switch {
	case err == nil:
	case errors.Is(err, ErrLockLost):
		slog.WarnContext(ctx, "idempotency lock lost", "error", err)
	default:
		slog.ErrorContext(ctx, msg, "error", err)
	}
}

// isUUID は、s が UUID のハイフン付きの形かを返す。
// uuid.Parse は波括弧や urn: の付いた形式も受け付けるため、長さも比較する。
func isUUID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && len(s) == len(u.String())
}

// scopedKey は、クライアントのキー key を、スコープで分けた保存先のキーに変換する。
func scopedKey(r *http.Request, key string) string {
	sum := sha256.Sum256([]byte(r.Method + " " + r.URL.Path + "\n" + key))
	return hex.EncodeToString(sum[:])
}

// requestHash は、本文のハッシュを返す。
func requestHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// recorder は、返答のステータスと Content-Type と本文を保持する http.ResponseWriter を表す。
// 後から変更したステータスやヘッダーは送信されないため、最初に書き込んだものだけを保持する。
type recorder struct {
	http.ResponseWriter
	status      int
	contentType string
	body        bytes.Buffer
	wroteHeader bool
}

// WriteHeader は、最初のステータスと Content-Type を保持してから書き込む。
func (r *recorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status = status
		r.contentType = r.Header().Get("Content-Type")
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(status)
}

// Write は、本文を保持してから書き込む。
func (r *recorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// Unwrap は、元の http.ResponseWriter を返す。
func (r *recorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
