// Package idempotency は、Idempotency-Key ヘッダーで再送を処理する。
package idempotency

import (
	"context"
	"errors"
	"time"
)

// ErrLockLost は、ロックがこのリクエストのものでなくなったことを表す。
var ErrLockLost = errors.New("idempotency: lock lost")

// State は、キーの処理を開始しようとした結果を表す。
type State int

const (
	// Started は、このリクエストが処理を開始したことを表す。
	Started State = iota
	// Replay は、同じキーの処理が完了していて、保存した返答があることを表す。
	Replay
	// InProgress は、同じキーの処理がまだ完了していないことを表す。
	InProgress
	// Mismatch は、同じキーで本文が違うことを表す。
	Mismatch
)

// Response は、保存する成功した返答を表す。
type Response struct {
	Status      int
	ContentType string
	Body        []byte
}

// Outcome は、Begin の結果を表す。
// State が Replay のときだけ、Response が入る。
type Outcome struct {
	State    State
	Response Response
}

// Lock は、処理中のリクエストのロックを表す。
type Lock struct {
	// Token は、ロックを取得したリクエストを識別する値を表す。
	Token string
	// Until は、ロックの有効期限を表す。
	Until time.Time
}

// Store は、キーごとの処理の状態と返答の保存先を表す。
type Store interface {
	// Begin は、キーの処理を開始し、その結果を返す。
	// キーが存在しない、保存した返答の有効期限が過ぎた、またはロックの有効期限が過ぎたときは、lock でロックを取得して Started を返す。
	Begin(ctx context.Context, key, requestHash string, lock Lock, now time.Time) (Outcome, error)
	// Complete は、token のロックを、成功した返答に置き換える。
	// ロックが token のものでなければ、何も変えずに ErrLockLost を返す。
	Complete(ctx context.Context, key, token string, response Response, expiresAt time.Time) error
	// Release は、token のロックを解放する。
	// ロックが token のものでなければ、何も変えずに ErrLockLost を返す。
	Release(ctx context.Context, key, token string) error
}
