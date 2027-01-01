// Command api は、設定を読み込み、依存を注入して annai API のサーバーを起動する。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/config"
	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
	ddb "github.com/RIKU-SEINO/annai/backend/internal/infra/dynamodb"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm/anthropic"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/system"
	"github.com/RIKU-SEINO/annai/backend/internal/logctx"
	"github.com/RIKU-SEINO/annai/backend/internal/usecase"
)

const (
	// readHeaderTimeout は、リクエストのヘッダーを読み終えるまでの上限を表す。
	readHeaderTimeout = 10 * time.Second
	// idleTimeout は、次のリクエストを待つ接続を閉じるまでの時間を表す。
	idleTimeout = 2 * time.Minute
	// writeTimeoutMargin は、返答の書き込みのタイムアウトを、リクエスト全体のタイムアウトより延長する時間を表す。
	writeTimeoutMargin = 10 * time.Second
	// responseTTL は、再送に返す返答を保存する有効期限を表す。
	responseTTL = time.Hour
)

// main は、ログの出力先を設定してサーバーを起動する。
func main() {
	slog.SetDefault(slog.New(logctx.NewHandler(slog.NewJSONHandler(os.Stdout, nil))))
	if err := serve(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

// serve は、依存を構築してサーバーを起動し、停止のシグナルを受けると終了する。
func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	h, err := newHandler(ctx, cfg)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: cfg.Addr, Handler: h,
		ReadHeaderTimeout: readHeaderTimeout, ReadTimeout: cfg.RequestTimeout,
		WriteTimeout: cfg.RequestTimeout + writeTimeoutMargin, IdleTimeout: idleTimeout,
	}
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	logStart(cfg)
	return serveUntilDone(ctx, srv, ln, cfg.RequestTimeout)
}

// logStart は、サーバーがリクエストの受け付けを開始したことを、使用する設定とともにログに出力する。
func logStart(cfg config.Config) {
	attrs := []slog.Attr{slog.String("addr", cfg.Addr), slog.String("llm_provider", string(cfg.LLMProvider))}
	if cfg.LLMProvider != config.Stub {
		attrs = append(attrs, slog.String("model", cfg.LLMModel))
	}
	slog.LogAttrs(context.Background(), slog.LevelInfo, "server started", attrs...)
}

// newHandler は、設定からコンポーネントを構築し、API の http.Handler を生成する。
func newHandler(ctx context.Context, cfg config.Config) (http.Handler, error) {
	navigator, err := newNavigator(cfg)
	if err != nil {
		return nil, err
	}
	db, err := ddb.NewClient(ctx, cfg.DynamoDB.Endpoint)
	if err != nil {
		return nil, err
	}
	clock := system.Clock{}
	runUsecase := usecase.NewRunService(ddb.NewRunRepository(db, cfg.DynamoDB.RunsTable, cfg.DynamoDB.StepsTable), navigator, clock, system.IDGenerator{})
	return handler.NewRouter(handler.NewServer(runUsecase), ddb.NewIdempotencyStore(db, cfg.DynamoDB.IdempotencyTable), handler.RouterOptions{
		AllowedOrigins: cfg.CORSAllowedOrigins,
		RequestTimeout: cfg.RequestTimeout,
		Idempotency:    idempotency.Options{Now: clock.Now, LockTTL: cfg.IdempotencyLockTTL, ResponseTTL: responseTTL},
	}), nil
}

// newNavigator は、設定に合う run.Navigator を生成する。
func newNavigator(cfg config.Config) (run.Navigator, error) {
	if cfg.LLMProvider == config.Stub {
		return llm.Stub{}, nil
	}
	return anthropic.NewNavigator(anthropic.Config{APIKey: cfg.LLMAPIKey.Value(), Model: cfg.LLMModel, Effort: cfg.LLMEffort, Timeout: cfg.LLMTimeout})
}

// serveUntilDone は、srv で ln のリクエストを処理し、ctx が終了すると、処理中のリクエストを shutdownTimeout まで待ってから停止する。
func serveUntilDone(ctx context.Context, srv *http.Server, ln net.Listener, shutdownTimeout time.Duration) error {
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
