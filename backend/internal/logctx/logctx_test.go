package logctx

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

// logLine は、ログの1行のうちテストで見る値を表す。
type logLine struct {
	RequestID string `json:"request_id"`
	RunID     string `json:"run_id"`
}

func logOnce(ctx context.Context, t *testing.T) logLine {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(NewHandler(slog.NewJSONHandler(&buf, nil)))
	logger.InfoContext(ctx, "request handled")
	var got logLine
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("log = %s: %v", buf.String(), err)
	}
	return got
}

func TestHandler(t *testing.T) {
	t.Run("リクエストのIDを格納したcontextの内側でrun_idを格納したとき、外側のcontextのログにも両方を付与する", func(t *testing.T) {
		// arrange
		outer := WithRequestID(context.Background(), "req-1")
		_ = WithRunID(outer, "run-1")

		// act
		got := logOnce(outer, t)

		// assert
		if got.RequestID != "req-1" || got.RunID != "run-1" {
			t.Fatalf("log = %+v", got)
		}
	})

	t.Run("リクエストのIDがないcontextでrun_idを格納したとき、run_idだけを付与する", func(t *testing.T) {
		// arrange
		ctx := WithRunID(context.Background(), "run-1")

		// act
		got := logOnce(ctx, t)

		// assert
		if got.RequestID != "" || got.RunID != "run-1" {
			t.Fatalf("log = %+v", got)
		}
	})

	t.Run("何も格納していないとき、どちらも付与しない", func(t *testing.T) {
		// act
		got := logOnce(context.Background(), t)

		// assert
		if got != (logLine{}) {
			t.Fatalf("log = %+v", got)
		}
	})
}
