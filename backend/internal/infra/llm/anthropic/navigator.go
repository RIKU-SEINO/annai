// Package anthropic は、Claude API に次の操作を問い合わせる run.Navigator を実装する。
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm"
)

// maxTokens は、返答のトークン数の上限を表す。
const maxTokens = 8000

// maxAttempts は、返答がスキーマに合わなかったときも含めた、問い合わせの回数の上限を表す。
const maxAttempts = 2

// stopSchemaEnforcementFailed は、返答がスキーマに合わずに停止したときの stop_reason を表す。
// SDK の sdk.BetaStopReason の定数にないため、ここで定義する。
const stopSchemaEnforcementFailed sdk.BetaStopReason = "schema_enforcement_failed"

// statusOverloaded は、Claude API が過負荷のときに返すステータスを表す。
const statusOverloaded = 529

// iterationFallback は、フォールバックしたモデルが回答したことを表す、トークン数の内訳の種類を表す。
const iterationFallback = "fallback_message"

const (
	// errorTypeInvalidRequest は、リクエストが誤っているときに API が返すエラーの種類を表す。
	errorTypeInvalidRequest = "invalid_request_error"
	// promptTooLongMessage は、入力がモデルのコンテキストウィンドウの上限を超えたときに、API のエラーの文に含まれる文言を表す。
	promptTooLongMessage = "prompt is too long"
)

const (
	// defaultRetryAfter は、API が待ち時間を返さなかったときに、利用者に提示する待ち時間を表す。
	defaultRetryAfter = 5 * time.Second
	// maxRetryAfter は、利用者に提示する待ち時間の上限を表す。
	maxRetryAfter = 60 * time.Second
)

// Config は、Navigator の設定を表す。
type Config struct {
	APIKey  string
	Model   string
	Effort  string
	Timeout time.Duration
	// BaseURL は、問い合わせ先を表す。
	BaseURL string
}

// Navigator は、Claude API に次の操作を問い合わせる run.Navigator の実装を表す。
type Navigator struct {
	client sdk.Client
	cfg    Config
}

var _ run.Navigator = (*Navigator)(nil)

// NewNavigator は、Navigator を生成する。
func NewNavigator(cfg Config) (*Navigator, error) {
	if err := validate(cfg); err != nil {
		return nil, err
	}
	// 過負荷のときは利用者に再送を待つよう求めるため、リトライを SDK に任せず、Decide の中で判断する。
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithMaxRetries(0)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	return &Navigator{client: sdk.NewClient(opts...), cfg: cfg}, nil
}

// validate は、cfg のエラーを返す。
func validate(cfg Config) error {
	switch {
	case cfg.APIKey == "":
		return &llm.ConfigError{Field: "api_key", Reason: "empty"}
	case cfg.Model == "":
		return &llm.ConfigError{Field: "model", Reason: "empty"}
	case cfg.Timeout <= 0:
		return &llm.ConfigError{Field: "timeout", Reason: "must be positive"}
	}
	switch sdk.BetaOutputConfigEffort(cfg.Effort) {
	case sdk.BetaOutputConfigEffortLow, sdk.BetaOutputConfigEffortMedium, sdk.BetaOutputConfigEffortHigh,
		sdk.BetaOutputConfigEffortXhigh, sdk.BetaOutputConfigEffortMax:
		return nil
	default:
		return &llm.ConfigError{Field: "effort", Reason: "unknown value " + strconv.Quote(cfg.Effort)}
	}
}

// Decide は、目的、画面、履歴から次の操作を1つ判断する。
func (n *Navigator) Decide(ctx context.Context, input run.NavigationInput) (run.Decision, error) {
	params, err := n.newParams(input)
	if err != nil {
		return run.Decision{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, n.cfg.Timeout)
	defer cancel()
	start := time.Now()
	var usage llm.Usage
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		msg, err := n.client.Beta.Messages.New(ctx, params)
		if err != nil {
			return run.Decision{}, toAPIError(err, usage)
		}
		addUsage(&usage, msg.Usage)
		if msg.StopReason == stopSchemaEnforcementFailed {
			if attempt < maxAttempts {
				slog.WarnContext(ctx, "llm retried", "stop_reason", string(msg.StopReason), "attempt", attempt)
			}
			continue
		}
		if n.fellBack(msg) {
			slog.WarnContext(ctx, "llm fell back", "model", string(msg.Model))
		}
		answer, err := answerOf(msg)
		if err != nil {
			return run.Decision{}, withUsage(err, usage)
		}
		return run.Decision{
			Action:        answer.Action,
			PreviousDone:  answer.PreviousDone,
			Note:          answer.Note,
			Model:         string(msg.Model),
			Effort:        n.cfg.Effort,
			PromptVersion: llm.PromptVersion,
			InputTokens:   usage.InputTokens,
			OutputTokens:  usage.OutputTokens,
			Duration:      time.Since(start),
		}, nil
	}
	answerErr := llm.NewAnswerError(llm.AnswerSchemaMismatch, run.ErrInvalidAction)
	answerErr.StopReason = string(stopSchemaEnforcementFailed)
	answerErr.Usage = usage
	return run.Decision{}, answerErr
}

// addUsage は、返答で使用したトークン数 u を usage に加算する。
// 最上位の数は回答したモデルの分のみのため、内訳があれば内訳を加算する。
func addUsage(usage *llm.Usage, u sdk.BetaUsage) {
	if len(u.Iterations) == 0 {
		usage.InputTokens += int(u.InputTokens)
		usage.OutputTokens += int(u.OutputTokens)
		return
	}
	for _, it := range u.Iterations {
		usage.InputTokens += int(it.InputTokens)
		usage.OutputTokens += int(it.OutputTokens)
	}
}

// fellBack は、msg を、指定したモデルではなくフォールバックしたモデルが回答したかを返す。
func (n *Navigator) fellBack(msg *sdk.BetaMessage) bool {
	for _, it := range msg.Usage.Iterations {
		if it.Type == iterationFallback {
			return true
		}
	}
	return string(msg.Model) != n.cfg.Model
}

// newParams は、input から Claude API へのリクエストを生成する。
func (n *Navigator) newParams(input run.NavigationInput) (sdk.BetaMessageNewParams, error) {
	system, ok := llm.SystemPrompt(input.Page.Format())
	if !ok {
		return sdk.BetaMessageNewParams{}, &llm.PromptMissingError{Format: input.Page.Format()}
	}
	return sdk.BetaMessageNewParams{
		Model:     sdk.Model(n.cfg.Model),
		MaxTokens: maxTokens,
		System:    []sdk.BetaTextBlockParam{{Text: system}},
		Messages:  []sdk.BetaMessageParam{sdk.NewBetaUserMessage(sdk.NewBetaTextBlock(llm.UserMessage(input)))},
		OutputConfig: sdk.BetaOutputConfigParam{
			Effort: sdk.BetaOutputConfigEffort(n.cfg.Effort),
			Format: sdk.BetaJSONOutputFormatParam{Schema: json.RawMessage(llm.AnswerSchema)},
		},
		Betas:     []sdk.AnthropicBeta{sdk.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: sdk.BetaFallbacksParamOfDefault(),
	}, nil
}

// answerOf は、最後まで生成された返答から llm.ParsedAnswer を生成する。
func answerOf(msg *sdk.BetaMessage) (llm.ParsedAnswer, error) {
	if msg.StopReason == sdk.BetaStopReasonModelContextWindowExceeded {
		answerErr := llm.NewAnswerError(llm.AnswerContextExceeded, run.ErrTooLarge)
		answerErr.StopReason = string(msg.StopReason)
		return llm.ParsedAnswer{}, answerErr
	}
	if msg.StopReason != sdk.BetaStopReasonEndTurn {
		answerErr := llm.NewAnswerError(llm.AnswerStopped, run.ErrInvalidAction)
		answerErr.StopReason = string(msg.StopReason)
		if msg.StopReason == sdk.BetaStopReasonRefusal {
			answerErr.RefusalCategory = string(msg.StopDetails.Category)
		}
		return llm.ParsedAnswer{}, answerErr
	}
	return llm.ParseAnswer(textOf(msg))
}

// withUsage は、err が llm.AnswerError の場合は、使用したトークン数 usage を記録して返す。
func withUsage(err error, usage llm.Usage) error {
	if answerErr, ok := errors.AsType[*llm.AnswerError](err); ok {
		answerErr.Usage = usage
	}
	return err
}

// textOf は、返答のテキストのブロックを連結して返す。
func textOf(msg *sdk.BetaMessage) string {
	var b strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return b.String()
}

// toAPIError は、SDK のエラーを、domain のエラーをラップした llm.APIError に変換して返す。
func toAPIError(err error, usage llm.Usage) error {
	if errors.Is(err, context.Canceled) {
		return llm.NewAPIError(llm.APICall{Cause: "canceled", Usage: usage}, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return llm.NewAPIError(llm.APICall{Cause: "timeout", Usage: usage}, &run.BusyError{RetryAfter: defaultRetryAfter})
	}
	apiErr, ok := errors.AsType[*sdk.Error](err)
	if !ok {
		return llm.NewAPIError(llm.APICall{Cause: err.Error(), Usage: usage}, &run.BusyError{RetryAfter: defaultRetryAfter})
	}
	call := llm.APICall{StatusCode: apiErr.StatusCode, Type: string(apiErr.Type()), RequestID: apiErr.RequestID, Usage: usage}
	return llm.NewAPIError(call, domainErrorOf(apiErr))
}

// domainErrorOf は、API のエラーの返答に対応する domain のエラーを返す。
func domainErrorOf(apiErr *sdk.Error) error {
	switch apiErr.StatusCode {
	case http.StatusTooManyRequests, statusOverloaded, http.StatusServiceUnavailable:
		return &run.BusyError{RetryAfter: retryAfter(apiErr.Response, time.Now())}
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
		return &run.BusyError{RetryAfter: defaultRetryAfter}
	case http.StatusRequestEntityTooLarge:
		return run.ErrTooLarge
	case http.StatusBadRequest:
		if isPromptTooLong(apiErr) {
			return run.ErrTooLarge
		}
		return run.ErrNavigatorUnavailable
	default:
		return run.ErrNavigatorUnavailable
	}
}

// isPromptTooLong は、apiErr が、入力がモデルのコンテキストウィンドウの上限を超えたことによるものかを返す。
func isPromptTooLong(apiErr *sdk.Error) bool {
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if string(apiErr.Type()) != errorTypeInvalidRequest || json.Unmarshal([]byte(apiErr.RawJSON()), &body) != nil {
		return false
	}
	return strings.Contains(body.Error.Message, promptTooLongMessage)
}

// retryAfter は、返答のヘッダーから、待ち時間を返す。
func retryAfter(resp *http.Response, now time.Time) time.Duration {
	if resp == nil {
		return defaultRetryAfter
	}
	d, ok := parseRetryAfter(resp.Header, now)
	if !ok || d <= 0 {
		return defaultRetryAfter
	}
	return min(d, maxRetryAfter)
}

// parseRetryAfter は、h からパースした待ち時間を返す。
func parseRetryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	if ms, err := strconv.ParseFloat(h.Get("Retry-After-Ms"), 64); err == nil {
		return toDuration(ms, time.Millisecond)
	}
	v := h.Get("Retry-After")
	if s, err := strconv.ParseFloat(v, 64); err == nil {
		return toDuration(s, time.Second)
	}
	if t, err := http.ParseTime(v); err == nil {
		return t.Sub(now), true
	}
	return 0, false
}

// toDuration は、unit を単位とする数 v を time.Duration に変換して返す。
func toDuration(v float64, unit time.Duration) (time.Duration, bool) {
	if math.IsNaN(v) || v <= 0 {
		return 0, false
	}
	return time.Duration(min(v*float64(unit), float64(maxRetryAfter))), true
}
