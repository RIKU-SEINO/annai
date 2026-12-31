package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
)

const (
	// statusProcessing は、キーの処理中を表す項目の状態を表す。
	statusProcessing = "processing"
	// statusDone は、返答を保存し終えたことを表す項目の状態を表す。
	statusDone = "done"
)

// ownedLockCondition は、項目がまだ処理中で、印が :token のものであることを表す条件式を表す。
// 項目が消えていても条件に合わないので、Complete で返答だけの項目を作らない。
const ownedLockCondition = "#s = :processing AND #t = :token"

// IdempotencyStore は、idempotency.Store を DynamoDB で実装する。
type IdempotencyStore struct {
	client *dynamodb.Client
	table  string
}

var _ idempotency.Store = (*IdempotencyStore)(nil)

// NewIdempotencyStore は、IdempotencyStore を生成する。
func NewIdempotencyStore(client *dynamodb.Client, table string) *IdempotencyStore {
	return &IdempotencyStore{client: client, table: table}
}

// idempotencyItem は、キーごとの項目を表す。
type idempotencyItem struct {
	Key           string `dynamodbav:"key"`
	Hash          string `dynamodbav:"hash"`
	Status        string `dynamodbav:"status"`
	Token         string `dynamodbav:"token,omitempty"`
	LockedUntilMs int64  `dynamodbav:"locked_until_ms"`
	ExpiresAtMs   int64  `dynamodbav:"expires_at_ms"`
	ExpiresAt     int64  `dynamodbav:"expires_at"`
	RespStatus    int    `dynamodbav:"response_status,omitempty"`
	RespType      string `dynamodbav:"response_content_type,omitempty"`
	RespBody      []byte `dynamodbav:"response_body,omitempty"`
}

// Begin は、キーの処理を始め、その結果を返す。
func (s *IdempotencyStore) Begin(ctx context.Context, key, hash string, lock idempotency.Lock, now time.Time) (idempotency.Outcome, error) {
	old, acquired, err := s.acquire(ctx, key, hash, lock, now)
	if err != nil {
		return idempotency.Outcome{}, err
	}
	if acquired {
		return idempotency.Outcome{State: idempotency.Started}, nil
	}
	return outcomeOf(old, hash), nil
}

// acquire は、キーの「処理中」の印を取る。
func (s *IdempotencyStore) acquire(ctx context.Context, key, hash string, lock idempotency.Lock, now time.Time) (old idempotencyItem, acquired bool, err error) {
	av, err := attributevalue.MarshalMap(idempotencyItem{
		Key: key, Hash: hash, Status: statusProcessing, Token: lock.Token, LockedUntilMs: lock.Until.UnixMilli(),
		ExpiresAtMs: lock.Until.UnixMilli(), ExpiresAt: ttlSeconds(lock.Until),
	})
	if err != nil {
		return idempotencyItem{}, false, newOpError("MarshalMap", s.table, err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(s.table),
		Item:                av,
		ConditionExpression: aws.String("attribute_not_exists(#k) OR (#s = :processing AND locked_until_ms <= :now) OR (#s = :done AND expires_at_ms <= :now)"),
		ExpressionAttributeNames: map[string]string{
			"#k": "key", "#s": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: statusProcessing},
			":done":       &types.AttributeValueMemberS{Value: statusDone},
			":now":        &types.AttributeValueMemberN{Value: strconv.FormatInt(now.UnixMilli(), 10)},
		},
		ReturnValuesOnConditionCheckFailure: types.ReturnValuesOnConditionCheckFailureAllOld,
	})
	if err == nil {
		return idempotencyItem{}, true, nil
	}
	failed, ok := errors.AsType[*types.ConditionalCheckFailedException](err)
	if !ok {
		return idempotencyItem{}, false, newOpError("PutItem", s.table, err)
	}
	if err := attributevalue.UnmarshalMap(failed.Item, &old); err != nil {
		return idempotencyItem{}, false, &CorruptItemError{Table: s.table, Key: key, cause: err.Error()}
	}
	return old, false, nil
}

// outcomeOf は、すでにある項目 old から、同じキーのリクエストの Outcome を返す。
func outcomeOf(old idempotencyItem, hash string) idempotency.Outcome {
	switch {
	case old.Hash != hash:
		return idempotency.Outcome{State: idempotency.Mismatch}
	case old.Status == statusDone:
		return idempotency.Outcome{State: idempotency.Replay, Response: idempotency.Response{Status: old.RespStatus, ContentType: old.RespType, Body: old.RespBody}}
	default:
		return idempotency.Outcome{State: idempotency.InProgress}
	}
}

// Complete は、成功した返答を保存する。
func (s *IdempotencyStore) Complete(ctx context.Context, key, token string, resp idempotency.Response, expiresAt time.Time) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(s.table),
		Key:                      map[string]types.AttributeValue{"key": &types.AttributeValueMemberS{Value: key}},
		ConditionExpression:      aws.String(ownedLockCondition),
		UpdateExpression:         aws.String("SET #s = :done, response_status = :rs, response_content_type = :rt, response_body = :rb, expires_at_ms = :ems, expires_at = :e REMOVE #t"),
		ExpressionAttributeNames: map[string]string{"#s": "status", "#t": "token"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: statusProcessing},
			":token":      &types.AttributeValueMemberS{Value: token},
			":done":       &types.AttributeValueMemberS{Value: statusDone},
			":rs":         &types.AttributeValueMemberN{Value: strconv.Itoa(resp.Status)},
			":rt":         &types.AttributeValueMemberS{Value: resp.ContentType},
			":rb":         &types.AttributeValueMemberB{Value: resp.Body},
			":ems":        &types.AttributeValueMemberN{Value: strconv.FormatInt(expiresAt.UnixMilli(), 10)},
			":e":          &types.AttributeValueMemberN{Value: strconv.FormatInt(ttlSeconds(expiresAt), 10)},
		},
	})
	switch {
	case err == nil:
		return nil
	case isConditionFailed(err):
		return fmt.Errorf("complete key %s: %w", key, idempotency.ErrLockLost)
	default:
		return newOpError("UpdateItem", s.table, err)
	}
}

// Release は、「処理中」の印を消す。
func (s *IdempotencyStore) Release(ctx context.Context, key, token string) error {
	_, err := s.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:                aws.String(s.table),
		Key:                      map[string]types.AttributeValue{"key": &types.AttributeValueMemberS{Value: key}},
		ConditionExpression:      aws.String(ownedLockCondition),
		ExpressionAttributeNames: map[string]string{"#s": "status", "#t": "token"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":processing": &types.AttributeValueMemberS{Value: statusProcessing},
			":token":      &types.AttributeValueMemberS{Value: token},
		},
	})
	switch {
	case err == nil:
		return nil
	case isConditionFailed(err):
		return fmt.Errorf("release key %s: %w", key, idempotency.ErrLockLost)
	default:
		return newOpError("DeleteItem", s.table, err)
	}
}
