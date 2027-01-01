package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/logctx"
)

// recoverPanic は、panic を 500 の返答に変換してログに出力するミドルウェアを返す。
// 書き込みを中断するための http.ErrAbortHandler は、net/http に処理させるため、再度 panic する。
func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(v)
			}
			slog.ErrorContext(r.Context(), "panic recovered", "value", v, "stack", string(debug.Stack()))
			if !rec.wrote {
				_ = writeProblem(rec, internalProblem())
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

// maxBodyBytes は、リクエストの本文のバイト数の上限を表す。
const maxBodyBytes = 1 << 20

// limitBody は、本文の読み込みに上限を設定するミドルウェアを返す。
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// withTimeout は、リクエストの context に timeout のデッドラインを設定するミドルウェアを返す。
func withTimeout(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if timeout <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// requestLog は、リクエストの ID を context に格納し、処理の終了をログに出力するミドルウェアを返す。
// パスは利用者が送った任意の文字列を含みうるため、ログに出力しない。
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := logctx.WithRequestID(r.Context(), newRequestID())
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))
		slog.InfoContext(ctx, "request handled", "method", r.Method, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

// requestIDBytes は、リクエストの ID に使う乱数のバイト数を表す。
const requestIDBytes = 8

// newRequestID は、リクエストを識別する乱数の ID を生成する。
func newRequestID() string {
	b := make([]byte, requestIDBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// statusRecorder は、返答のステータスと、書き込んだかどうかを保持する http.ResponseWriter を表す。
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

// WriteHeader は、最初のステータスを保持してから書き込む。
func (r *statusRecorder) WriteHeader(status int) {
	if !r.wrote {
		r.status = status
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(status)
}

// Write は、書き込んだことを記録してから書き込む。
func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

// Unwrap は、元の http.ResponseWriter を返す。
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// corsMaxAge は、ブラウザがプリフライトの結果をキャッシュしてよい時間を表す。
const corsMaxAge = 10 * time.Minute

// cors は、allowed に含まれるオリジンにだけ CORS のヘッダーを付けるミドルウェアを返す。
func cors(allowed []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")
			origin := r.Header.Get("Origin")
			if origin != "" && slices.Contains(allowed, origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "POST")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
				w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
				w.Header().Set("Access-Control-Max-Age", strconv.Itoa(int(corsMaxAge.Seconds())))
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
