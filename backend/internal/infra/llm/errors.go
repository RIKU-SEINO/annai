package llm

import (
	"fmt"
	"log/slog"
)

// ConfigError は、Navigator の不正な設定を表す。
type ConfigError struct {
	// Field は、不正な設定の項目を表す。
	Field  string
	Reason string
}

// Error は、エラーの文を返す。
func (e *ConfigError) Error() string {
	return fmt.Sprintf("llm: invalid config (field=%s): %s", e.Field, e.Reason)
}

// PromptMissingError は、画面の取得形式に対応するプロンプトがないことを表す。
type PromptMissingError struct {
	Format string
}

// Error は、エラーの文を返す。
func (e *PromptMissingError) Error() string {
	return fmt.Sprintf("llm: prompt missing (format=%s)", e.Format)
}

// Usage は、失敗するまでに使用したトークン数を表す。
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// attrs は、ログに出力するフィールドを返す。
func (u Usage) attrs() []slog.Attr {
	return []slog.Attr{slog.Int("input_tokens", u.InputTokens), slog.Int("output_tokens", u.OutputTokens)}
}

// APICall は、失敗した API の呼び出しの情報を表す。
type APICall struct {
	// StatusCode は、HTTP のステータスを表す。
	StatusCode int
	// Type は、API が返したエラーの種類（overloaded_error など）を表す。
	Type      string
	RequestID string
	// Cause は、API に届かなかったときの理由を表す。
	Cause string
	Usage Usage
}

// APIError は、LLM の API の呼び出しの失敗を表す。
type APIError struct {
	APICall
	domain error
}

// NewAPIError は、call の失敗を、domain のエラーをラップした APIError を生成する。
func NewAPIError(call APICall, domain error) *APIError {
	return &APIError{APICall: call, domain: domain}
}

// Error は、エラーの文を返す。
func (e *APIError) Error() string {
	msg := fmt.Sprintf("llm: api call failed (status=%d type=%s request_id=%s)", e.StatusCode, e.Type, e.RequestID)
	if e.Cause != "" {
		msg += ": " + e.Cause
	}
	return msg + ": " + e.domain.Error()
}

// Unwrap は、対応する domain のエラーを返す。
func (e *APIError) Unwrap() error {
	return e.domain
}

// LogValue は、ログに出力するフィールドを返す。
func (e *APIError) LogValue() slog.Value {
	attrs := []slog.Attr{slog.String("msg", e.Error()), slog.Int("status", e.StatusCode), slog.String("type", e.Type), slog.String("request_id", e.RequestID)}
	return slog.GroupValue(append(attrs, e.Usage.attrs()...)...)
}

// AnswerReason は、LLM の返答が使えなかった理由を表す。
type AnswerReason string

const (
	// AnswerUnreadable は、返答を JSON としてパースできないことを表す。
	AnswerUnreadable AnswerReason = "unreadable"
	// AnswerBreaksRule は、返答が操作のルールに合わないことを表す。
	AnswerBreaksRule AnswerReason = "breaks_rule"
	// AnswerStopped は、返答が最後まで生成されずに停止したことを表す。
	AnswerStopped AnswerReason = "stopped"
	// AnswerSchemaMismatch は、リトライしても返答がスキーマに合わなかったことを表す。
	AnswerSchemaMismatch AnswerReason = "schema_mismatch"
	// AnswerContextExceeded は、入力がモデルのコンテキストウィンドウの上限に達して停止したことを表す。
	AnswerContextExceeded AnswerReason = "context_exceeded"
)

// AnswerError は、LLM の返答が使えないことを表す。
type AnswerError struct {
	Reason     AnswerReason
	StopReason string
	// RefusalCategory は、LLM が拒否したときの理由の分類を表す。
	RefusalCategory string
	Usage           Usage
	domain          error
}

// NewAnswerError は、reason で返答が使えないことを、domain のエラーをラップした AnswerError を生成する。
func NewAnswerError(reason AnswerReason, domain error) *AnswerError {
	return &AnswerError{Reason: reason, domain: domain}
}

// Error は、エラーの文を返す。
func (e *AnswerError) Error() string {
	return fmt.Sprintf("llm: unusable answer (reason=%s stop_reason=%s): %v", e.Reason, e.StopReason, e.domain)
}

// Unwrap は、対応する domain のエラーを返す。
func (e *AnswerError) Unwrap() error {
	return e.domain
}

// LogValue は、ログに出力するフィールドを返す。
func (e *AnswerError) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("msg", e.Error()), slog.String("reason", string(e.Reason)),
		slog.String("stop_reason", e.StopReason), slog.String("refusal_category", e.RefusalCategory),
	}
	return slog.GroupValue(append(attrs, e.Usage.attrs()...)...)
}
