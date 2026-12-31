// Package logctx は、run_id とリクエストの ID を context に載せ、slog のログに毎回付ける。
package logctx

import (
	"context"
	"log/slog"
	"sync"
)

// key は、context に値を載せるときのキーの型を表す。
type key int

// fieldsKey は、context に載せる fields のキーを表す。
const fieldsKey key = iota

// fields は、ログに付ける値を表す。
type fields struct {
	requestID string
	mu        sync.Mutex
	runID     string
}

// setRunID は、run_id を覚える。
func (f *fields) setRunID(runID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runID = runID
}

// getRunID は、覚えた run_id を返す。
func (f *fields) getRunID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runID
}

// WithRequestID は、リクエストの ID を載せた context を返す。
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, fieldsKey, &fields{requestID: requestID})
}

// WithRunID は、run_id を載せた context を返す。
// WithRequestID で作った context の内側で呼ぶと、その context のログにも run_id が付く。
func WithRunID(ctx context.Context, runID string) context.Context {
	if f, ok := ctx.Value(fieldsKey).(*fields); ok {
		f.setRunID(runID)
		return ctx
	}
	f := &fields{}
	f.setRunID(runID)
	return context.WithValue(ctx, fieldsKey, f)
}

// Handler は、context に載った run_id とリクエストの ID をログに付ける slog.Handler を表す。
type Handler struct {
	slog.Handler
}

// NewHandler は、next をラップした Handler を生成する。
func NewHandler(next slog.Handler) *Handler {
	return &Handler{Handler: next}
}

// Handle は、run_id とリクエストの ID を付けてから、ログを次の Handler に渡す。
func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	if f, ok := ctx.Value(fieldsKey).(*fields); ok {
		if f.requestID != "" {
			r.AddAttrs(slog.String("request_id", f.requestID))
		}
		if runID := f.getRunID(); runID != "" {
			r.AddAttrs(slog.String("run_id", runID))
		}
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs は、attrs を足した Handler を返す。
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{Handler: h.Handler.WithAttrs(attrs)}
}

// WithGroup は、グループ name を足した Handler を返す。
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{Handler: h.Handler.WithGroup(name)}
}
