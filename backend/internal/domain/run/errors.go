package run

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrInvalidInput は、クライアントから来た値がルールに合わないことを表す。
	ErrInvalidInput = errors.New("run: invalid input")
	// ErrInvalidAction は、LLM が返した操作がルールに合わないことを表す。
	ErrInvalidAction = errors.New("run: invalid action")
	// ErrTargetNotOnPage は、操作の要素のインデックスが、最後に送信された画面にないことを表す。
	ErrTargetNotOnPage = errors.New("run: target not on page")
	// ErrNotFound は、Run が見つからないことを表す。
	ErrNotFound = errors.New("run: not found")
	// ErrConflict は、同じ Run が同時に更新されたことを表す。
	ErrConflict = errors.New("run: conflict")
	// ErrLimitExceeded は、利用上限を超えたことを表す。
	ErrLimitExceeded = errors.New("run: limit exceeded")
	// ErrTooLarge は、画面の内容が大きすぎて案内できないことを表す。
	ErrTooLarge = errors.New("run: too large")
	// ErrRunEnded は、終了した Run を続けようとしたことを表す。
	ErrRunEnded = errors.New("run: ended")
	// ErrNoStep は、結果を記録するステップがないことを表す。
	ErrNoStep = errors.New("run: no step")
	// ErrNavigatorUnavailable は、認証や残高の問題で LLM が使えないことを表す。
	ErrNavigatorUnavailable = errors.New("run: navigator unavailable")
)

// BusyError は、LLM が過負荷で応答できないことを表す。
type BusyError struct {
	RetryAfter time.Duration
}

// Error は、エラーの文を返す。
func (e *BusyError) Error() string {
	return fmt.Sprintf("run: navigator busy (retry_after=%s)", e.RetryAfter)
}
