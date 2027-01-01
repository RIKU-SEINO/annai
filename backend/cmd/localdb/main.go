// Command localdb は、DynamoDB Local にテーブルを作成する。
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/RIKU-SEINO/annai/backend/internal/config"
	ddb "github.com/RIKU-SEINO/annai/backend/internal/infra/dynamodb"
)

// main は、テーブルを作成し、結果をログに出力する。
func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("table creation failed", "error", err)
		os.Exit(1)
	}
	slog.Info("tables created")
}

// run は、API サーバーと同じ設定を読み込み、DynamoDB Local にテーブルを作成する。
func run(ctx context.Context) error {
	cfg := config.LoadDynamoDB()
	if cfg.Endpoint == "" {
		// 誤って AWS にテーブルを作成しないよう、ローカルのエンドポイントが設定されていなければ停止する。
		return &config.Error{Key: "DYNAMODB_ENDPOINT", Reason: "required to avoid creating tables on AWS"}
	}
	client, err := ddb.NewClient(ctx, cfg.Endpoint)
	if err != nil {
		return err
	}
	return ddb.CreateTables(ctx, client, ddb.Tables{Runs: cfg.RunsTable, Steps: cfg.StepsTable, Idempotency: cfg.IdempotencyTable})
}
