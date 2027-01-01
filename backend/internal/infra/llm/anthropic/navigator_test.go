package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm"
)

const testModel = "claude-sonnet-5-6"

type reply struct {
	status          int
	errorType       string
	errorMessage    string
	headers         map[string]string
	delay           time.Duration
	model           string
	stopReason      string
	refusalCategory string
	iterations      []apiIteration
	text            string
}

type apiIteration struct {
	Type         string `json:"type"`
	Model        string `json:"model"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

type apiStopDetails struct {
	Type     string `json:"type"`
	Category string `json:"category"`
}

type apiText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type apiUsage struct {
	InputTokens  int            `json:"input_tokens"`
	OutputTokens int            `json:"output_tokens"`
	Iterations   []apiIteration `json:"iterations,omitempty"`
}

type apiMessage struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Role        string          `json:"role"`
	Model       string          `json:"model"`
	Content     []apiText       `json:"content"`
	StopReason  string          `json:"stop_reason"`
	StopDetails *apiStopDetails `json:"stop_details,omitempty"`
	Usage       apiUsage        `json:"usage"`
}

// apiRequest は、テストで検証する、Claude API へのリクエストの項目を表す。
type apiRequest struct {
	Model    string    `json:"model"`
	System   []apiText `json:"system"`
	Messages []struct {
		Content []apiText `json:"content"`
	} `json:"messages"`
	Fallbacks    json.RawMessage `json:"fallbacks"`
	OutputConfig struct {
		Effort string `json:"effort"`
		Format struct {
			Type   string          `json:"type"`
			Schema json.RawMessage `json:"schema"`
		} `json:"format"`
	} `json:"output_config"`
}

func message(rep reply) []byte {
	model := rep.model
	if model == "" {
		model = testModel
	}
	m := apiMessage{
		ID: "msg_1", Type: "message", Role: "assistant", Model: model,
		Content:    []apiText{{Type: "text", Text: rep.text}},
		StopReason: rep.stopReason,
		Usage:      apiUsage{InputTokens: 100, OutputTokens: 20, Iterations: rep.iterations},
	}
	if rep.refusalCategory != "" {
		m.StopDetails = &apiStopDetails{Type: "refusal", Category: rep.refusalCategory}
	}
	b, _ := json.Marshal(m)
	return b
}

type fakeAPI struct {
	replies  []reply
	requests []apiRequest
	headers  []http.Header
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req apiRequest
	_ = json.Unmarshal(body, &req)
	f.requests = append(f.requests, req)
	f.headers = append(f.headers, r.Header.Clone())
	rep := f.replies[0]
	f.replies = f.replies[1:]
	if rep.delay > 0 {
		select {
		case <-time.After(rep.delay):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	for k, v := range rep.headers {
		w.Header().Set(k, v)
	}
	if rep.status != 0 && rep.status != http.StatusOK {
		w.Header().Set("Request-Id", "req_1")
		w.WriteHeader(rep.status)
		_, _ = w.Write(errorBody(rep))
		return
	}
	_, _ = w.Write(message(rep))
}

func errorBody(rep reply) []byte {
	errType, msg := rep.errorType, rep.errorMessage
	if errType == "" {
		errType, msg = "authentication_error", "x"
	}
	var body struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	body.Type = "error"
	body.Error.Type, body.Error.Message = errType, msg
	b, _ := json.Marshal(body)
	return b
}

func input(t *testing.T) run.NavigationInput {
	t.Helper()
	p, err := run.NewPage("https://example.com/", "会員トップ", "page-agent/1", "[3]<a >契約情報 />")
	if err != nil {
		t.Fatal(err)
	}
	return run.NavigationInput{
		Goal:           "送付先を変えたい",
		Event:          run.HistoryEvent{Type: run.Operated, Succeeded: true},
		PreviousAction: run.Operate,
		Page:           p,
		History: []run.HistoryItem{{
			Event: run.HistoryEvent{Type: run.GoalEvent, Goal: "送付先を変えたい"},
			Title: "トップ", ActionType: run.Operate, OperationKind: run.Click, TargetTexts: []string{"ログイン"},
		}},
	}
}

func testConfig(baseURL string) Config {
	return Config{APIKey: "test", Model: testModel, Effort: "medium", Timeout: time.Second, BaseURL: baseURL}
}

func newTestNavigator(t *testing.T, api *fakeAPI, timeout time.Duration) *Navigator {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	cfg := testConfig(srv.URL)
	cfg.Timeout = timeout
	n, err := NewNavigator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

const clickAnswer = `{"type":"operate","operation":{"kind":"click","target":3,"value":null},"targets":[],"label":"ここを押す","message":"契約情報から変えられます","options":[],"outcome":null,"reason":null,"previous_done":null,"note":""}`

func TestNavigator_Decide(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		replies []reply
		check   func(t *testing.T, d run.Decision, err error)
	}{
		{"返答がルールに合うとき、操作と記録を返す", []reply{{stopReason: "end_turn", text: clickAnswer}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil {
				t.Fatal(err)
			}
			op, _ := d.Action.Operation()
			if target, _ := op.Target(); d.Action.Type() != run.Operate || op.Kind() != run.Click || target != 3 {
				t.Fatalf("action = %v %v %d", d.Action.Type(), op.Kind(), target)
			}
			if d.PreviousDone != nil {
				t.Fatalf("PreviousDone = %v", *d.PreviousDone)
			}
			if d.PromptVersion != llm.PromptVersion || d.Effort != "medium" || d.InputTokens != 100 || d.OutputTokens != 20 {
				t.Fatalf("decision = %+v", d)
			}
		}},
		{"返答にメモがあるとき、メモを記録する", []reply{{stopReason: "end_turn", text: `{"type":"operate","operation":{"kind":"back","target":null,"value":null},"targets":[],"label":"戻る","message":"戻ります","options":[],"outcome":null,"reason":null,"previous_done":null,"note":"プランAは月3000円"}`}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil || d.Note != "プランAは月3000円" {
				t.Fatalf("decision = %+v, err = %v", d, err)
			}
		}},
		{"返答に依頼が済んだかの判断があるとき、その判断を記録する", []reply{{stopReason: "end_turn", text: `{"type":"request","operation":null,"targets":[3],"label":"契約情報を開く","message":"契約情報を開いてください","options":[],"outcome":null,"reason":null,"previous_done":false,"note":""}`}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil || d.PreviousDone == nil || *d.PreviousDone {
				t.Fatalf("decision = %+v, err = %v", d, err)
			}
		}},
		{"フォールバックで別のモデルが回答したとき、回答したモデルを記録する", []reply{{model: "claude-opus-5-6", stopReason: "end_turn", text: clickAnswer}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil {
				t.Fatal(err)
			}
			if d.Model != "claude-opus-5-6" {
				t.Fatalf("model = %q", d.Model)
			}
		}},
		{"フォールバックしたとき、拒否したモデルの分も含めて、内訳のトークン数を合算する", []reply{{model: "claude-opus-5-6", stopReason: "end_turn", text: clickAnswer, iterations: []apiIteration{
			{Type: "message", Model: testModel, InputTokens: 300, OutputTokens: 0},
			{Type: "fallback_message", Model: "claude-opus-5-6", InputTokens: 100, OutputTokens: 20},
		}}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil || d.InputTokens != 400 || d.OutputTokens != 20 {
				t.Fatalf("decision = %+v, err = %v", d, err)
			}
		}},
		{"スキーマに合わずに停止したとき、1回のみリトライし、トークン数を合算する", []reply{{stopReason: "schema_enforcement_failed"}, {stopReason: "end_turn", text: clickAnswer}}, func(t *testing.T, d run.Decision, err error) {
			if err != nil {
				t.Fatal(err)
			}
			if d.InputTokens != 200 || d.OutputTokens != 40 {
				t.Fatalf("tokens = %d %d", d.InputTokens, d.OutputTokens)
			}
		}},
		{"2回続けてスキーマに合わないとき、使用したトークン数を保持するAnswerErrorを返す", []reply{{stopReason: "schema_enforcement_failed"}, {stopReason: "schema_enforcement_failed"}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerSchemaMismatch || answerErr.Usage.OutputTokens != 40 || !errors.Is(err, run.ErrInvalidAction) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"拒否されたとき、停止の理由と分類とトークン数を保持するAnswerErrorを返す", []reply{{stopReason: "refusal", refusalCategory: "cyber"}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerStopped || answerErr.StopReason != "refusal" || answerErr.RefusalCategory != "cyber" || answerErr.Usage.InputTokens != 100 || !errors.Is(err, run.ErrInvalidAction) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"トークン数の上限で停止したとき、AnswerStoppedを返す", []reply{{stopReason: "max_tokens", text: `{"type":`}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerStopped || answerErr.StopReason != "max_tokens" {
				t.Fatalf("err = %v", err)
			}
		}},
		{"コンテキストウィンドウの上限で停止したとき、ErrTooLargeをラップしたAnswerContextExceededを返す", []reply{{stopReason: "model_context_window_exceeded"}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerContextExceeded || !errors.Is(err, run.ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"返答をJSONとしてパースできないとき、AnswerUnreadableを返す", []reply{{stopReason: "end_turn", text: "次は契約情報です"}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerUnreadable || !errors.Is(err, run.ErrInvalidAction) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"返答がルールに合わないとき、domainのエラーをラップしたAnswerBreaksRuleを返す", []reply{{stopReason: "end_turn", text: `{"type":"operate","operation":{"kind":"click","target":null,"value":null},"targets":[],"label":"押す","message":"x","options":[],"outcome":null,"reason":null,"previous_done":null,"note":""}`}}, func(t *testing.T, _ run.Decision, err error) {
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerBreaksRule || !errors.Is(err, run.ErrInvalidAction) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"キーが不正なとき、ステータスと種類とリクエストのIDを保持し、ErrNavigatorUnavailableをラップしたAPIErrorを返す", []reply{{status: http.StatusUnauthorized}}, func(t *testing.T, _ run.Decision, err error) {
			apiErr, ok := errors.AsType[*llm.APIError](err)
			if !ok || apiErr.StatusCode != http.StatusUnauthorized || apiErr.Type != "authentication_error" || apiErr.RequestID != "req_1" || !errors.Is(err, run.ErrNavigatorUnavailable) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"リクエストが大きすぎて拒否されたとき、ErrTooLargeをラップしたAPIErrorを返す", []reply{{status: http.StatusRequestEntityTooLarge}}, func(t *testing.T, _ run.Decision, err error) {
			apiErr, ok := errors.AsType[*llm.APIError](err)
			if !ok || apiErr.StatusCode != http.StatusRequestEntityTooLarge || !errors.Is(err, run.ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"入力が長すぎて拒否されたとき、ErrTooLargeをラップしたAPIErrorを返す", []reply{{status: http.StatusBadRequest, errorType: "invalid_request_error", errorMessage: "prompt is too long: 210000 tokens > 200000 maximum"}}, func(t *testing.T, _ run.Decision, err error) {
			apiErr, ok := errors.AsType[*llm.APIError](err)
			if !ok || apiErr.StatusCode != http.StatusBadRequest || !errors.Is(err, run.ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"別の理由でリクエストが不正なとき、ErrNavigatorUnavailableをラップしたAPIErrorを返す", []reply{{status: http.StatusBadRequest, errorType: "invalid_request_error", errorMessage: "model: unknown model"}}, func(t *testing.T, _ run.Decision, err error) {
			if !errors.Is(err, run.ErrNavigatorUnavailable) {
				t.Fatalf("err = %v", err)
			}
		}},
		{"サーバーエラーのとき、既定の待ち時間を保持するBusyErrorを返す", []reply{{status: http.StatusInternalServerError}}, func(t *testing.T, _ run.Decision, err error) {
			busy, ok := errors.AsType[*run.BusyError](err)
			if !ok || busy.RetryAfter != defaultRetryAfter {
				t.Fatalf("err = %v", err)
			}
		}},
		{"リトライの後にAPIがエラーを返したとき、それまでのトークン数を保持するAPIErrorを返す", []reply{{stopReason: "schema_enforcement_failed"}, {status: statusOverloaded}}, func(t *testing.T, _ run.Decision, err error) {
			apiErr, ok := errors.AsType[*llm.APIError](err)
			if !ok || apiErr.Usage.InputTokens != 100 {
				t.Fatalf("err = %v", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			api := &fakeAPI{replies: tt.replies}
			n := newTestNavigator(t, api, time.Second)

			// act
			d, err := n.Decide(context.Background(), input(t))

			// assert
			tt.check(t, d, err)
		})
	}
}

func TestNavigator_Decide_待つ時間(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		headers map[string]string
		want    time.Duration
	}{
		{"Retry-Afterが秒数のとき、その秒数を返す", map[string]string{"Retry-After": "12"}, 12 * time.Second},
		{"retry-after-msがあるとき、Retry-Afterより優先して使う", map[string]string{"Retry-After-Ms": "1500", "Retry-After": "12"}, 1500 * time.Millisecond},
		{"Retry-Afterが長すぎるとき、上限を返す", map[string]string{"Retry-After": "3600"}, maxRetryAfter},
		{"Retry-Afterをパースできないとき、既定の時間を返す", map[string]string{"Retry-After": "soon"}, defaultRetryAfter},
		{"Retry-Afterがないとき、既定の時間を返す", nil, defaultRetryAfter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			api := &fakeAPI{replies: []reply{{status: statusOverloaded, headers: tt.headers}}}
			n := newTestNavigator(t, api, time.Second)

			// act
			_, err := n.Decide(context.Background(), input(t))

			// assert
			busy, ok := errors.AsType[*run.BusyError](err)
			if !ok || busy.RetryAfter != tt.want {
				t.Fatalf("err = %v", err)
			}
		})
	}

	t.Run("Retry-Afterが日時のとき、その日時までの時間を返す", func(t *testing.T) {
		// arrange
		at := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
		api := &fakeAPI{replies: []reply{{status: statusOverloaded, headers: map[string]string{"Retry-After": at}}}}
		n := newTestNavigator(t, api, time.Second)

		// act
		_, err := n.Decide(context.Background(), input(t))

		// assert
		busy, ok := errors.AsType[*run.BusyError](err)
		if !ok || busy.RetryAfter < 28*time.Second || busy.RetryAfter > 30*time.Second {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("タイムアウトまでに返答がないとき、BusyErrorを返す", func(t *testing.T) {
		// arrange
		api := &fakeAPI{replies: []reply{{delay: time.Second, stopReason: "end_turn", text: clickAnswer}}}
		n := newTestNavigator(t, api, 50*time.Millisecond)

		// act
		_, err := n.Decide(context.Background(), input(t))

		// assert
		if _, ok := errors.AsType[*run.BusyError](err); !ok {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestNavigator_Decide_時間の上限(t *testing.T) {
	t.Run("リトライを含めた全体がタイムアウトを超えたとき、BusyErrorを返す", func(t *testing.T) {
		// arrange
		api := &fakeAPI{replies: []reply{{delay: 60 * time.Millisecond, stopReason: "schema_enforcement_failed"}, {delay: 60 * time.Millisecond, stopReason: "end_turn", text: clickAnswer}}}
		n := newTestNavigator(t, api, 100*time.Millisecond)

		// act
		_, err := n.Decide(context.Background(), input(t))

		// assert
		if _, ok := errors.AsType[*run.BusyError](err); !ok {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("APIに接続できないとき、既定の待ち時間を保持するBusyErrorを返す", func(t *testing.T) {
		// arrange
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()
		n, err := NewNavigator(testConfig(srv.URL))
		if err != nil {
			t.Fatal(err)
		}

		// act
		_, err = n.Decide(context.Background(), input(t))

		// assert
		busy, ok := errors.AsType[*run.BusyError](err)
		if !ok || busy.RetryAfter != defaultRetryAfter {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestNavigator_Decide_ログ(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		replies []reply
		want    string
	}{
		{"スキーマに合わずにリトライしたとき、llm retriedを出力する", []reply{{stopReason: "schema_enforcement_failed"}, {stopReason: "end_turn", text: clickAnswer}}, "msg=\"llm retried\""},
		{"フォールバックしたモデルが回答したとき、llm fell backを出力する", []reply{{model: "claude-opus-5-6", stopReason: "end_turn", text: clickAnswer}}, "msg=\"llm fell back\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })
			n := newTestNavigator(t, &fakeAPI{replies: tt.replies}, time.Second)

			// act
			_, err := n.Decide(context.Background(), input(t))

			// assert
			if err != nil || !strings.Contains(buf.String(), tt.want) {
				t.Fatalf("err = %v, log = %s", err, buf.String())
			}
		})
	}
}

func TestNavigator_Decide_リクエスト(t *testing.T) {
	t.Run("プロンプト、フォールバック、effort、返答のスキーマを設定し、入力をタグで囲んで送信する", func(t *testing.T) {
		// arrange
		api := &fakeAPI{replies: []reply{{stopReason: "end_turn", text: clickAnswer}}}
		n := newTestNavigator(t, api, time.Second)
		system, _ := llm.SystemPrompt("page-agent/1")

		// act
		_, err := n.Decide(context.Background(), input(t))

		// assert
		if err != nil {
			t.Fatal(err)
		}
		req := api.requests[0]
		if len(req.System) != 1 || req.System[0].Text != system {
			t.Fatal("システムプロンプトがない")
		}
		if string(req.Fallbacks) != `"default"` {
			t.Fatalf("fallbacks = %s", req.Fallbacks)
		}
		if !strings.Contains(api.headers[0].Get("Anthropic-Beta"), "server-side-fallback-2026-07-01") {
			t.Fatalf("anthropic-beta = %q", api.headers[0].Get("Anthropic-Beta"))
		}
		oc := req.OutputConfig
		if oc.Effort != "medium" || oc.Format.Type != "json_schema" || len(oc.Format.Schema) == 0 {
			t.Fatalf("output_config = %+v", oc)
		}
		text := req.Messages[0].Content[0].Text
		for _, want := range []string{"<goal>\n送付先を変えたい\n</goal>", "<history>\n1. 出来事：利用者が目的を依頼した「送付先を変えたい」。判断：「トップ」で operate click「ログイン」\n</history>", "<event>\n最後に表示した操作は operate。その後、annai が操作を実行した\n</event>", "<page_title>\n会員トップ\n</page_title>", "<page>\n[3]<a >契約情報 />\n</page>"} {
			if !strings.Contains(text, want) {
				t.Fatalf("%q がない: %s", want, text)
			}
		}
	})
}

func TestNewNavigator(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		modify func(c *Config)
		field  string
	}{
		{"キーがないとき、api_keyのConfigErrorを返す", func(c *Config) { c.APIKey = "" }, "api_key"},
		{"モデルがないとき、modelのConfigErrorを返す", func(c *Config) { c.Model = "" }, "model"},
		{"時間が0のとき、timeoutのConfigErrorを返す", func(c *Config) { c.Timeout = 0 }, "timeout"},
		{"未知のeffortのとき、effortのConfigErrorを返す", func(c *Config) { c.Effort = "ultra" }, "effort"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			cfg := testConfig("")
			tt.modify(&cfg)

			// act
			_, err := NewNavigator(cfg)

			// assert
			cfgErr, ok := errors.AsType[*llm.ConfigError](err)
			if !ok || cfgErr.Field != tt.field {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// supportedSchemaKeywords は、構造化出力のスキーマで使用できるキーワードを表す。
// API が受け付けても検証しない minLength と maxLength は、有効だと誤解しないよう含めない。
var supportedSchemaKeywords = map[string]bool{
	"type": true, "properties": true, "items": true, "required": true, "additionalProperties": true,
	"anyOf": true, "const": true, "enum": true, "description": true, "title": true, "default": true,
	"format": true, "pattern": true, "minItems": true,
}

// schemaProblems は、スキーマ raw の中で、構造化出力が受け付けない箇所を返す。
func schemaProblems(raw json.RawMessage, path string) []string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return []string{path + ": オブジェクトでない"}
	}
	var problems []string
	if string(obj["type"]) == `"object"` && string(obj["additionalProperties"]) != "false" {
		problems = append(problems, path+": additionalProperties が false でない")
	}
	for k, child := range obj {
		switch {
		case !supportedSchemaKeywords[k]:
			problems = append(problems, path+": 受け付けないキーワード "+k)
		case k == "minItems" && string(child) != "0" && string(child) != "1":
			problems = append(problems, path+": minItems が 0 か 1 でない")
		case k == "properties":
			var props map[string]json.RawMessage
			_ = json.Unmarshal(child, &props)
			for name, p := range props {
				problems = append(problems, schemaProblems(p, path+"/properties/"+name)...)
			}
		case k == "items":
			problems = append(problems, schemaProblems(child, path+"/items")...)
		case k == "anyOf":
			var list []json.RawMessage
			_ = json.Unmarshal(child, &list)
			for i, c := range list {
				problems = append(problems, schemaProblems(c, fmt.Sprintf("%s/anyOf/%d", path, i))...)
			}
		}
	}
	return problems
}

func TestSchemaProblems(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		schema string
		want   int
	}{
		{"使用できるキーワードのみのとき、問題を返さない", `{"type":"object","properties":{"a":{"type":"array","minItems":1,"items":{"type":"string"}}},"required":["a"],"additionalProperties":false}`, 0},
		{"プロパティの名前がキーワードと同じであっても、問題にしない", `{"type":"object","properties":{"not":{"type":"string"}},"additionalProperties":false}`, 0},
		{"notがあるとき、問題にする", `{"not":{"type":"string"}}`, 1},
		{"x-で始まるキーワードがあるとき、問題にする", `{"type":"string","x-order":1}`, 1},
		{"ネストしたスキーマにmultipleOfがあるとき、問題にする", `{"type":"object","properties":{"a":{"type":"integer","multipleOf":2}},"additionalProperties":false}`, 1},
		{"minItemsが2のとき、問題にする", `{"type":"array","minItems":2}`, 1},
		{"additionalPropertiesがないとき、問題にする", `{"type":"object","properties":{}}`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got := schemaProblems(json.RawMessage(tt.schema), "")

			// assert
			if len(got) != tt.want {
				t.Fatalf("problems = %v, want %d", got, tt.want)
			}
		})
	}
}

func TestNavigatorAnswerSchema_構造化出力が受け付けない語を使っていない(t *testing.T) {
	// act
	problems := schemaProblems(llm.AnswerSchema, "")

	// assert
	if len(problems) > 0 {
		t.Fatalf("スキーマに問題がある: %v", problems)
	}
}
