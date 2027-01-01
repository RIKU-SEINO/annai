// Package dynamodb は、run.Repository と idempotency.Store を DynamoDB で実装する。
package dynamodb

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// ttlAttribute は、DynamoDB が TTL で項目を削除するための属性の名前を表す。
const ttlAttribute = "expires_at"

// tableWaitTimeout は、作成したテーブルが利用可能になるまで待つ時間の上限を表す。
const tableWaitTimeout = 30 * time.Second

// CreateTables は、ローカルの開発環境とテストで使うテーブルを作成する。
func CreateTables(ctx context.Context, client *dynamodb.Client, runsTable, idempotencyTable string) error {
	if err := createTable(ctx, client, runsTable, "id"); err != nil {
		return err
	}
	return createTable(ctx, client, idempotencyTable, "key")
}

// createTable は、key を主キーにしたテーブル name を作成し、TTL を有効にする。
func createTable(ctx context.Context, client *dynamodb.Client, name, key string) error {
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:            aws.String(name),
		AttributeDefinitions: []types.AttributeDefinition{{AttributeName: aws.String(key), AttributeType: types.ScalarAttributeTypeS}},
		KeySchema:            []types.KeySchemaElement{{AttributeName: aws.String(key), KeyType: types.KeyTypeHash}},
		BillingMode:          types.BillingModePayPerRequest,
	})
	if _, exists := errors.AsType[*types.ResourceInUseException](err); err != nil && !exists {
		return newOpError("CreateTable", name, err)
	}
	waiter := dynamodb.NewTableExistsWaiter(client)
	if err := waiter.Wait(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(name)}, tableWaitTimeout); err != nil {
		return newOpError("WaitTableExists", name, err)
	}
	return enableTTL(ctx, client, name)
}

// enableTTL は、テーブル name で TTL が有効でなければ、有効にする。
func enableTTL(ctx context.Context, client *dynamodb.Client, name string) error {
	out, err := client.DescribeTimeToLive(ctx, &dynamodb.DescribeTimeToLiveInput{TableName: aws.String(name)})
	if err != nil {
		return newOpError("DescribeTimeToLive", name, err)
	}
	if d := out.TimeToLiveDescription; d != nil && (d.TimeToLiveStatus == types.TimeToLiveStatusEnabled || d.TimeToLiveStatus == types.TimeToLiveStatusEnabling) {
		return nil
	}
	_, err = client.UpdateTimeToLive(ctx, &dynamodb.UpdateTimeToLiveInput{
		TableName:               aws.String(name),
		TimeToLiveSpecification: &types.TimeToLiveSpecification{AttributeName: aws.String(ttlAttribute), Enabled: aws.Bool(true)},
	})
	if err != nil {
		return newOpError("UpdateTimeToLive", name, err)
	}
	return nil
}

// ttlSeconds は、有効期限 t を切り上げた TTL の秒数を返す。
func ttlSeconds(t time.Time) int64 {
	s := t.Unix()
	if t.Nanosecond() > 0 {
		s++
	}
	return s
}
