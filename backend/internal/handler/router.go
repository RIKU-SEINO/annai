package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/handler/oapi"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
)

// RouterOptions は、NewRouter の設定を表す。
type RouterOptions struct {
	// AllowedOrigins は、CORS で許可するオリジンを表す。
	AllowedOrigins []string
	// Idempotency は、Idempotency-Key のミドルウェアの設定を表す。
	// WriteError は NewRouter が設定する。
	Idempotency idempotency.Options
	// RequestTimeout は、1つのリクエストの処理のタイムアウトを表す。
	RequestTimeout time.Duration
}

// NewRouter は、エンドポイントとミドルウェアを組み合わせた http.Handler を生成する。
func NewRouter(server *Server, store idempotency.Store, opts RouterOptions) http.Handler {
	routes := &patternMux{ServeMux: http.NewServeMux(), api: map[string]bool{}}
	routes.ServeMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	registerAPI(server, routes)

	idempotencyOpts := opts.Idempotency
	idempotencyOpts.WriteError = writeFailure
	withIdempotency := idempotency.Middleware(store, idempotencyOpts)(routes)
	dispatch := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := routes.Handler(r)
		switch {
		case pattern == "":
			writeUnmatched(w, r, routes.ServeMux)
		case routes.api[pattern]:
			withIdempotency.ServeHTTP(w, r)
		default:
			routes.ServeHTTP(w, r)
		}
	})
	return requestLog(recoverPanic(cors(opts.AllowedOrigins)(limitBody(withTimeout(opts.RequestTimeout)(dispatch)))))
}

// patternMux は、API のエンドポイントとして登録したパターンを保持する http.ServeMux を表す。
type patternMux struct {
	*http.ServeMux
	api map[string]bool
}

// HandleFunc は、pattern を API のパターンとして記録してから登録する。
func (m *patternMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.api[pattern] = true
	m.ServeMux.HandleFunc(pattern, handler)
}

// probeMethods は、パスが受け付けるメソッドを調べるときに試すメソッドを表す。
var probeMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// writeUnmatched は、どのパターンにも該当しなかったリクエストに、404 か 405 の problem を書き込む。
func writeUnmatched(w http.ResponseWriter, r *http.Request, mux *http.ServeMux) {
	var allowed []string
	for _, method := range probeMethods {
		probe := r.Clone(r.Context())
		probe.Method = method
		if _, pattern := mux.Handler(probe); pattern != "" {
			allowed = append(allowed, method)
		}
	}
	p := notFoundProblem()
	if len(allowed) > 0 {
		p = methodNotAllowedProblem()
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	}
	logFailure(r.Context(), p, nil)
	_ = writeProblem(w, p)
}

// registerAPI は、生成したコードで server をラップし、API のエンドポイントを mux に登録する。
func registerAPI(server *Server, mux oapi.ServeMux) {
	strict := oapi.NewStrictHandlerWithOptions(server, nil, oapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			p := invalidRequestProblem()
			if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
				p = requestTooLargeProblem()
			}
			logFailure(r.Context(), p, err, slog.String("error", err.Error()))
			_ = writeProblem(w, p)
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if rec, ok := w.(*statusRecorder); ok && rec.wrote {
				slog.InfoContext(r.Context(), "response write failed", "error", err)
				return
			}
			p := internalProblem()
			logFailure(r.Context(), p, err, slog.String("error", err.Error()))
			_ = writeProblem(w, p)
		},
	})
	oapi.HandlerWithOptions(strict, oapi.StdHTTPServerOptions{
		BaseRouter:  mux,
		Middlewares: []oapi.MiddlewareFunc{trackWrites},
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			p, attr := paramProblem(err)
			logFailure(r.Context(), p, err, attr)
			_ = writeProblem(w, p)
		},
	})
}

// trackWrites は、書き込んだかどうかを ResponseErrorHandlerFunc が判別できるよう、statusRecorder でラップするミドルウェアを返す。
func trackWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&statusRecorder{ResponseWriter: w, status: http.StatusOK}, r)
	})
}

// paramProblem は、パラメーターの誤り err に対応する problem と、ログに出力する値を返す。
// err の文はパスの値を含むことがあるため、ログにはパラメーターの名前のみを出力する。
func paramProblem(err error) (problem, slog.Attr) {
	if paramErr, ok := errors.AsType[*oapi.InvalidParamFormatError](err); ok {
		attr := slog.String("param", paramErr.ParamName)
		if paramErr.ParamName == "run_id" {
			return runNotFoundProblem(), attr
		}
		return invalidRequestProblem(), attr
	}
	return invalidRequestProblem(), slog.String("error_type", fmt.Sprintf("%T", err))
}
