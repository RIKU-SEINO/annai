// Package logctx は、run_id とリクエストの ID を context に格納し、slog のすべてのログに付与する。
package logctx

import (
	"context"
	"log/slog"
	"sync"
)

// key は、context に値を格納するときのキーの型を表す。
type key int

// fieldsKey は、context に格納する fields のキーを表す。
const fieldsKey key = iota

// fields は、ログに付与する値を表す。
type fields struct {
	requestID string
	mu        sync.Mutex
	runID     string
}

// setRunID は、run_id を保持する。
func (f *fields) setRunID(runID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runID = runID
}

// getRunID は、保持した run_id を返す。
func (f *fields) getRunID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runID
}

// WithRequestID は、リクエストの ID を格納した context を返す。
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, fieldsKey, &fields{requestID: requestID})
}

// WithRunID は、run_id を格納した context を返す。
// WithRequestID で生成した context の内側で呼ぶと、その context のログにも run_id を付与する。
func WithRunID(ctx context.Context, runID string) context.Context {
	if f, ok := ctx.Value(fieldsKey).(*fields); ok {
		f.setRunID(runID)
		return ctx
	}
	f := &fields{}
	f.setRunID(runID)
	return context.WithValue(ctx, fieldsKey, f)
}

// Handler は、context に格納した run_id とリクエストの ID をログに付与する slog.Handler を表す。
type Handler struct {
	slog.Handler
}

// NewHandler は、next をラップした Handler を生成する。
func NewHandler(next slog.Handler) *Handler {
	return &Handler{Handler: next}
}

// Handle は、run_id とリクエストの ID を付与してから、ログを次の Handler に渡す。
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

// WithAttrs は、attrs を追加した Handler を返す。
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{Handler: h.Handler.WithAttrs(attrs)}
}

// WithGroup は、グループ name を追加した Handler を返す。
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{Handler: h.Handler.WithGroup(name)}
}
