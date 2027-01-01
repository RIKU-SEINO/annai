// Package apitest_test は、API を HTTP で呼び出し、features/ のシナリオどおりに動作するかを検証する。
package apitest_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/cucumber/godog"

	ddb "github.com/RIKU-SEINO/annai/backend/internal/infra/dynamodb"
)

func TestFeatures(t *testing.T) {
	// arrange
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("DYNAMODB_ENDPOINT がないため、スキップする（bin/dev の中で実行する）")
	}
	ctx := context.Background()
	client, err := ddb.NewClient(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	tables := ddb.Tables{Runs: "apitest-runs-" + suffix, Steps: "apitest-steps-" + suffix, Idempotency: "apitest-idem-" + suffix}
	if err := ddb.CreateTables(ctx, client, tables); err != nil {
		t.Fatal(err)
	}
	runRepository := ddb.NewRunRepository(client, tables.Runs, tables.Steps)
	store := ddb.NewIdempotencyStore(client, tables.Idempotency)
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			newScenario(runRepository, store).register(sc)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"features"}, Strict: true, TestingT: t},
	}

	// act
	status := suite.Run()

	// assert
	if status != 0 {
		t.Fatalf("シナリオが失敗した（status = %d）", status)
	}
}
