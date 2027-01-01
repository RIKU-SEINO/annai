package dynamodb

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
)

// OpError は、DynamoDB の操作の失敗を表す。
type OpError struct {
	// Op は、失敗した操作の名前（GetItem、PutItem など）を表す。
	Op    string
	Table string
	// Code は、AWS のエラーコードを表す。
	Code  string
	cause string
}

// newOpError は、SDK のエラー err から OpError を生成する。
func newOpError(op, table string, err error) *OpError {
	e := &OpError{Op: op, Table: table, cause: err.Error()}
	if apiErr, ok := errors.AsType[smithy.APIError](err); ok {
		e.Code = apiErr.ErrorCode()
	}
	return e
}

// Error は、エラーの文を返す。
func (e *OpError) Error() string {
	return fmt.Sprintf("dynamodb: operation failed (op=%s table=%s code=%s): %s", e.Op, e.Table, e.Code, e.cause)
}

// LogValue は、ログに出力するフィールドを返す。
func (e *OpError) LogValue() slog.Value {
	return slog.GroupValue(slog.String("msg", e.Error()), slog.String("op", e.Op), slog.String("table", e.Table), slog.String("code", e.Code))
}

// isConditionFailed は、err が条件付きの書き込みで条件に合わなかったことを表すかを返す。
func isConditionFailed(err error) bool {
	_, ok := errors.AsType[*types.ConditionalCheckFailedException](err)
	return ok
}

// CorruptItemError は、保存した項目を読み込めないか、domain のルールに合わないことを表す。
type CorruptItemError struct {
	Table string
	// Key は、項目の主キーの値（run_id など）を表す。
	Key   string
	cause string
}

// Error は、エラーの文を返す。
func (e *CorruptItemError) Error() string {
	return fmt.Sprintf("dynamodb: corrupt item (table=%s key=%s): %s", e.Table, e.Key, e.cause)
}

// LogValue は、ログに出力するフィールドを返す。
func (e *CorruptItemError) LogValue() slog.Value {
	return slog.GroupValue(slog.String("msg", e.Error()), slog.String("table", e.Table), slog.String("key", e.Key))
}
