package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
	"github.com/RIKU-SEINO/annai/backend/internal/usecase"
)

// fakeUsecase は、決まった結果を返し、受け取った値を保持する handler.RunUsecase を表す。
type fakeUsecase struct {
	action       run.Action
	step         int
	previousDone *bool
	err          error
	panics       bool
	// waits が true の場合は、context が終了するまで待ってから、そのエラーを返す。
	waits bool
	// calls は、StartRun と ContinueRun を呼ばれた回数を表す。
	calls int
	// goal、base、event は、受け取った目的、ステップの番号、出来事を表す。
	goal  string
	base  int
	event run.Event
}

func (f *fakeUsecase) StartRun(ctx context.Context, goal string, _ run.Page) (usecase.StepResult, error) {
	f.calls++
	f.goal = goal
	if f.panics {
		panic("boom")
	}
	if f.waits {
		<-ctx.Done()
		return usecase.StepResult{}, ctx.Err()
	}
	return f.result(), f.err
}

func (f *fakeUsecase) ContinueRun(_ context.Context, _ run.ID, base int, event run.Event, _ run.Page) (usecase.StepResult, error) {
	f.calls++
	f.base, f.event = base, event
	return f.result(), f.err
}

// result は、f の値から usecase.StepResult を生成する。
func (f *fakeUsecase) result() usecase.StepResult {
	step := f.step
	if step == 0 {
		step = 1
	}
	return usecase.StepResult{RunID: testRunID, Step: step, Decision: run.Decision{Action: f.action, PreviousDone: f.previousDone, Note: "料金は月額500円"}}
}

// passStore は、どのリクエストも初めてとして扱い、呼ばれた回数と保存した返答を保持する idempotency.Store を表す。
type passStore struct {
	mu        sync.Mutex
	outcome   idempotency.Outcome
	beginErr  error
	begins    int
	completed []idempotency.Response
}

func (s *passStore) Begin(context.Context, string, string, idempotency.Lock, time.Time) (idempotency.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begins++
	return s.outcome, s.beginErr
}

func (s *passStore) Complete(_ context.Context, _, _ string, resp idempotency.Response, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp.Body = append([]byte(nil), resp.Body...)
	s.completed = append(s.completed, resp)
	return nil
}

func (s *passStore) Release(context.Context, string, string) error { return nil }

func (s *passStore) beginCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.begins
}

// testKey は、テストで使う Idempotency-Key を表す。
const testKey = "7b9e2c1a-4f3d-4e8a-9c2b-1d5e6f7a8b9c"

// testRunID は、テストで使う run_id を表す。
const testRunID = "3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70"

const validBody = `{"goal":"送付先を変えたい","page":{"url":"https://example.com/a?x=1","title":"会員トップ","format":"page-agent/1","content":"[3]<a >契約情報 />"}}`

// continuePage は、POST /runs/{run_id}/steps の本文に入れる画面を表す。
const continuePage = `"page":{"url":"https://example.com/b","title":"契約情報","format":"page-agent/1","content":"[3]<a >変更 />"}`

// continueBody は、base_step を 1、出来事を event とする POST /runs/{run_id}/steps の本文を返す。
func continueBody(event string) string {
	return `{"base_step":1,"event":` + event + `,` + continuePage + `}`
}

func newRouter(t *testing.T, uc *fakeUsecase) http.Handler {
	t.Helper()
	return newRouterWithStore(t, uc, &passStore{})
}

func newRouterWithStore(t *testing.T, uc *fakeUsecase, store idempotency.Store) http.Handler {
	t.Helper()
	return handler.NewRouter(handler.NewServer(uc), store, handler.RouterOptions{
		AllowedOrigins: []string{"https://shop.example"},
		Idempotency:    idempotency.Options{Now: time.Now, LockTTL: time.Minute, ResponseTTL: time.Hour},
	})
}

// problemType は、rec の problem の type を返す。
func problemType(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var got struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body = %s: %v", rec.Body, err)
	}
	return got.Type
}

// actionJSON は、返答の action を読み取るための型を表す。
type actionJSON struct {
	Type      string `json:"type"`
	Operation *struct {
		Kind   string  `json:"kind"`
		Target *int    `json:"target"`
		Value  *string `json:"value"`
	} `json:"operation"`
	Confirm *bool   `json:"confirm"`
	Targets []int   `json:"targets"`
	Label   *string `json:"label"`
	Message string  `json:"message"`
	Outcome *string `json:"outcome"`
	Reason  *string `json:"reason"`
}

// responseJSON は、返答の本文を読み取るための型を表す。
type responseJSON struct {
	RunID        string     `json:"run_id"`
	Step         int        `json:"step"`
	Action       actionJSON `json:"action"`
	PreviousDone *bool      `json:"previous_done"`
}

// decodeResponse は、rec が 200 であることを確かめ、本文を responseJSON に変換して返す。
func decodeResponse(t *testing.T, rec *httptest.ResponseRecorder) responseJSON {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
	}
	var got responseJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body = %s: %v", rec.Body, err)
	}
	return got
}

func TestRouter_requestTimeout(t *testing.T) {
	t.Run("リクエスト全体のタイムアウトを超えたとき、503のbusyと既定のRetry-Afterを返す", func(t *testing.T) {
		// arrange
		h := handler.NewRouter(handler.NewServer(&fakeUsecase{waits: true}), &passStore{}, handler.RouterOptions{
			Idempotency:    idempotency.Options{Now: time.Now, LockTTL: time.Minute, ResponseTTL: time.Hour},
			RequestTimeout: time.Millisecond,
		})

		// act
		rec := post(h, "/runs", validBody)

		// assert
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "/problems/busy") || rec.Header().Get("Retry-After") != "5" {
			t.Fatalf("code = %d, Retry-After = %q, body = %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
		}
	})
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(idempotency.HeaderName, testKey)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func actionOf(t *testing.T, spec run.ActionSpec) run.Action {
	t.Helper()
	a, err := run.NewAction(spec)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// clickAction は、要素のインデックス3をクリックする operate の Action を返す。
func clickAction(t *testing.T) run.Action {
	t.Helper()
	target := 3
	return actionOf(t, run.ActionSpec{
		Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &target}, Label: "契約情報を開く", Message: "契約情報から変えられます",
	})
}

func TestRouter_StartRun(t *testing.T) {
	t.Run("操作を判断したとき、200でrun_idとステップの番号と操作を返し、値のないフィールドとメモを省略する", func(t *testing.T) {
		// arrange
		uc := &fakeUsecase{action: clickAction(t)}
		h := newRouter(t, uc)

		// act
		rec := post(h, "/runs", validBody)

		// assert
		got := decodeResponse(t, rec)
		if got.RunID != testRunID || got.Step != 1 || uc.goal != "送付先を変えたい" {
			t.Fatalf("body = %s, goal = %q", rec.Body, uc.goal)
		}
		a := got.Action
		if a.Type != "operate" || a.Operation == nil || a.Operation.Kind != "click" || a.Operation.Target == nil || *a.Operation.Target != 3 || a.Label == nil || *a.Label != "契約情報を開く" {
			t.Fatalf("body = %s", rec.Body)
		}
		for _, field := range []string{`"value"`, `"targets"`, `"options"`, `"outcome"`, `"reason"`, `"previous_done"`, `"note"`, "料金"} {
			if strings.Contains(rec.Body.String(), field) {
				t.Fatalf("返答に %s が含まれる: %s", field, rec.Body)
			}
		}
	})

	// arrange
	tests := []struct {
		name       string
		body       string
		err        error
		wantStatus int
		wantType   string
	}{
		{"対応していない取得形式のとき、400を返す", strings.Replace(validBody, "page-agent/1", "page-agent/9", 1), nil, 400, "/problems/invalid-request"},
		{"本文がJSONでないとき、400を返す", "{", nil, 400, "/problems/invalid-request"},
		{"入力がルールに合わないとき、400を返す", validBody, run.ErrInvalidInput, 400, "/problems/invalid-request"},
		{"画面の内容が大きすぎるとき、413を返す", validBody, run.ErrTooLarge, 413, "/problems/page-too-large"},
		{"本文が上限を超えるとき、413を返す", strings.Replace(validBody, "契約情報", strings.Repeat("あ", 1<<20), 1), nil, 413, "/problems/request-too-large"},
		{"要素のインデックスが画面にないとき、502を返す", validBody, run.ErrTargetNotOnPage, 502, "/problems/invalid-answer"},
		{"LLMの操作がルールに合わないとき、502を返す", validBody, run.ErrInvalidAction, 502, "/problems/invalid-answer"},
		{"同じRunが同時に更新されたとき、409を返す", validBody, run.ErrConflict, 409, "/problems/run-conflict"},
		{"ステップの上限を超えたとき、429を返す", validBody, run.ErrLimitExceeded, 429, "/problems/limit-exceeded"},
		{"LLMが使えないとき、503を返す", validBody, run.ErrNavigatorUnavailable, 503, "/problems/unavailable"},
		{"想定していないエラーのとき、500を返し内部の詳細を返さない", validBody, errors.New("boom"), 500, "/problems/internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{action: clickAction(t), err: tt.err})

			// act
			rec := post(h, "/runs", tt.body)

			// assert
			if rec.Code != tt.wantStatus {
				t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("Content-Type = %q", ct)
			}
			if got := problemType(t, rec); got != tt.wantType {
				t.Fatalf("type = %q", got)
			}
			if tt.err != nil && strings.Contains(rec.Body.String(), tt.err.Error()) {
				t.Fatalf("返答にエラーの文が含まれる: %s", rec.Body)
			}
		})
	}
}

func TestRouter_ContinueRun(t *testing.T) {
	// arrange
	body := continueBody(`{"type":"operated","succeeded":true}`)
	path := "/runs/" + testRunID + "/steps"

	t.Run("run_idがUUIDの形でないとき、処理を呼ばずに404を返す", func(t *testing.T) {
		// arrange
		uc := &fakeUsecase{action: clickAction(t)}
		h := newRouter(t, uc)

		// act
		rec := post(h, "/runs/run-1/steps", body)

		// assert
		if rec.Code != http.StatusNotFound || problemType(t, rec) != "/problems/run-not-found" || uc.calls != 0 {
			t.Fatalf("code = %d, calls = %d, body = %s", rec.Code, uc.calls, rec.Body.String())
		}
	})

	// arrange
	errorTests := []struct {
		name       string
		err        error
		wantStatus int
		wantType   string
	}{
		{"Runが見つからないとき、404を返す", run.ErrNotFound, http.StatusNotFound, "/problems/run-not-found"},
		{"baseか出来事を受け付けないとき、400を返す", run.ErrInvalidInput, http.StatusBadRequest, "/problems/invalid-request"},
		{"ステップの上限を超えたとき、429を返す", run.ErrLimitExceeded, http.StatusTooManyRequests, "/problems/limit-exceeded"},
	}
	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{err: tt.err})

			// act
			rec := post(h, path, body)

			// assert
			if rec.Code != tt.wantStatus || problemType(t, rec) != tt.wantType {
				t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
			}
		})
	}

	// arrange
	retryTests := []struct {
		name       string
		retryAfter time.Duration
		want       string
	}{
		{"LLMが過負荷のとき、503とRetry-Afterを返す", 10 * time.Second, "10"},
		{"待ち時間に端数があるとき、秒に切り上げる", 1200 * time.Millisecond, "2"},
		{"待ち時間が1秒より短いとき、1秒にする", time.Millisecond, "1"},
		{"待ち時間が不明なとき、既定の秒数にする", 0, "5"},
	}
	for _, tt := range retryTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{err: &run.BusyError{RetryAfter: tt.retryAfter}})

			// act
			rec := post(h, path, body)

			// assert
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != tt.want {
				t.Fatalf("code = %d, Retry-After = %q", rec.Code, rec.Header().Get("Retry-After"))
			}
		})
	}

	// arrange
	eventTests := []struct {
		name  string
		event string
		want  func(t *testing.T, e run.Event)
	}{
		{"operatedで成功を送ったとき、成功したoperatedを渡す", `{"type":"operated","succeeded":true}`, func(t *testing.T, e run.Event) {
			if e.Type() != run.Operated || !e.Succeeded() {
				t.Fatalf("event = %+v", e)
			}
		}},
		{"operatedで失敗を送ったとき、失敗したoperatedを渡す", `{"type":"operated","succeeded":false}`, func(t *testing.T, e run.Event) {
			if e.Type() != run.Operated || e.Succeeded() {
				t.Fatalf("event = %+v", e)
			}
		}},
		{"skippedを送ったとき、skippedを渡す", `{"type":"skipped"}`, func(t *testing.T, e run.Event) {
			if e.Type() != run.Skipped {
				t.Fatalf("event = %+v", e)
			}
		}},
		{"goalを送ったとき、目的の文を渡す", `{"type":"goal","goal":"解約したい"}`, func(t *testing.T, e run.Event) {
			if e.Type() != run.GoalEvent || e.Goal() != "解約したい" {
				t.Fatalf("event = %+v", e)
			}
		}},
		{"選択肢の番号で回答したとき、その番号を渡す", `{"type":"answered","answer":{"option":1}}`, func(t *testing.T, e run.Event) {
			if i, ok := e.Answer().Option(); e.Type() != run.Answered || !ok || i != 1 {
				t.Fatalf("event = %+v", e)
			}
		}},
		{"自由記述で回答したとき、その文を渡す", `{"type":"answered","answer":{"text":"両方"}}`, func(t *testing.T, e run.Event) {
			if e.Type() != run.Answered || e.Answer().Text() != "両方" {
				t.Fatalf("event = %+v", e)
			}
		}},
	}
	for _, tt := range eventTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			uc := &fakeUsecase{action: clickAction(t)}
			h := newRouter(t, uc)

			// act
			rec := post(h, path, continueBody(tt.event))

			// assert
			if rec.Code != http.StatusOK || uc.base != 1 {
				t.Fatalf("code = %d, base = %d, body = %s", rec.Code, uc.base, rec.Body.String())
			}
			tt.want(t, uc.event)
		})
	}

	// arrange
	badEventTests := []struct {
		name  string
		event string
	}{
		{"未知の出来事の種類のとき、処理を呼ばずに400を返す", `{"type":"maybe"}`},
		{"operatedにsucceededがないとき、処理を呼ばずに400を返す", `{"type":"operated"}`},
		{"operated以外にsucceededがあるとき、処理を呼ばずに400を返す", `{"type":"skipped","succeeded":true}`},
		{"goalに目的の文がないとき、処理を呼ばずに400を返す", `{"type":"goal"}`},
		{"goal以外に目的の文があるとき、処理を呼ばずに400を返す", `{"type":"changed","goal":"解約したい"}`},
		{"answeredに回答がないとき、処理を呼ばずに400を返す", `{"type":"answered"}`},
		{"answered以外に回答があるとき、処理を呼ばずに400を返す", `{"type":"skipped","answer":{"option":0}}`},
		{"回答に選択肢の番号と自由記述の文の両方があるとき、処理を呼ばずに400を返す", `{"type":"answered","answer":{"option":0,"text":"両方"}}`},
		{"回答に選択肢の番号と自由記述の文のどちらもないとき、処理を呼ばずに400を返す", `{"type":"answered","answer":{}}`},
		{"回答の選択肢の番号が負のとき、処理を呼ばずに400を返す", `{"type":"answered","answer":{"option":-1}}`},
		{"回答の自由記述の文が空白のみのとき、処理を呼ばずに400を返す", `{"type":"answered","answer":{"text":" "}}`},
	}
	for _, tt := range badEventTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			uc := &fakeUsecase{action: clickAction(t)}
			h := newRouter(t, uc)

			// act
			rec := post(h, path, continueBody(tt.event))

			// assert
			if rec.Code != http.StatusBadRequest || problemType(t, rec) != "/problems/invalid-request" || uc.calls != 0 {
				t.Fatalf("code = %d, calls = %d, body = %s", rec.Code, uc.calls, rec.Body.String())
			}
		})
	}

	t.Run("ステップの番号とprevious_doneがあるとき、そのまま返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t), step: 4, previousDone: new(true)})

		// act
		rec := post(h, path, body)

		// assert
		got := decodeResponse(t, rec)
		if got.Step != 4 || got.PreviousDone == nil || !*got.PreviousDone {
			t.Fatalf("body = %s", rec.Body)
		}
	})

	t.Run("previous_doneがfalseのとき、省略せずにfalseを返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t), previousDone: new(false)})

		// act
		rec := post(h, path, body)

		// assert
		got := decodeResponse(t, rec)
		if got.PreviousDone == nil || *got.PreviousDone {
			t.Fatalf("body = %s", rec.Body)
		}
	})
}

func TestRouter_actionConversion(t *testing.T) {
	// arrange
	path := "/runs/" + testRunID + "/steps"
	body := continueBody(`{"type":"changed"}`)

	t.Run("operateのinputのとき、操作の種類と要素のインデックスと入力する内容を返す", func(t *testing.T) {
		// arrange
		target := 3
		a := actionOf(t, run.ActionSpec{
			Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Input, Target: &target, Value: "東京都"}, Label: "都道府県を入力", Message: "都道府県を入力します",
		})
		h := newRouter(t, &fakeUsecase{action: a})

		// act
		rec := post(h, path, body)

		// assert
		op := decodeResponse(t, rec).Action.Operation
		if op == nil || op.Kind != "input" || op.Target == nil || *op.Target != 3 || op.Value == nil || *op.Value != "東京都" {
			t.Fatalf("body = %s", rec.Body)
		}
	})

	t.Run("operateのbackのとき、要素のインデックスと入力する内容を省略する", func(t *testing.T) {
		// arrange
		a := actionOf(t, run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Back}, Label: "前のページに戻る", Message: "前のページに戻ります"})
		h := newRouter(t, &fakeUsecase{action: a})

		// act
		rec := post(h, path, body)

		// assert
		if op := decodeResponse(t, rec).Action.Operation; op == nil || op.Kind != "back" || op.Target != nil || op.Value != nil {
			t.Fatalf("body = %s", rec.Body)
		}
	})

	// arrange
	confirmTests := []struct {
		name    string
		confirm bool
	}{
		{"確認してから実行するoperateのとき、confirmにtrueを返す", true},
		{"確認せずに実行するoperateのとき、confirmにfalseを返す", false},
	}
	for _, tt := range confirmTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			target := 3
			a := actionOf(t, run.ActionSpec{
				Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &target}, Confirm: tt.confirm, Label: "「申し込む」を押す", Message: "申し込みを確定します",
			})
			h := newRouter(t, &fakeUsecase{action: a})

			// act
			rec := post(h, path, body)

			// assert
			if got := decodeResponse(t, rec).Action.Confirm; got == nil || *got != tt.confirm {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}

	t.Run("requestのとき、枠で囲む要素のインデックスと文言を返し、operationとconfirmを省略する", func(t *testing.T) {
		// arrange
		a := actionOf(t, run.ActionSpec{Type: run.Request, Targets: []int{3, 5}, Label: "住所を入力", Message: "新しい住所を入力してください"})
		h := newRouter(t, &fakeUsecase{action: a})

		// act
		rec := post(h, path, body)

		// assert
		got := decodeResponse(t, rec).Action
		if got.Type != "request" || len(got.Targets) != 2 || got.Targets[0] != 3 || got.Targets[1] != 5 || got.Label == nil || *got.Label != "住所を入力" || got.Operation != nil || got.Confirm != nil {
			t.Fatalf("body = %s", rec.Body)
		}
	})

	t.Run("askの選択肢を返すとき、文言と説明を返す", func(t *testing.T) {
		// arrange
		a := actionOf(t, run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "契約者の住所", Description: "契約書の宛先"}, {Label: "送付先"}}})
		h := newRouter(t, &fakeUsecase{action: a})

		// act
		rec := post(h, path, body)

		// assert
		want := `"options":[{"description":"契約書の宛先","label":"契約者の住所"},{"label":"送付先"}]`
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	// arrange
	finishTests := []struct {
		name       string
		outcome    run.Outcome
		reason     run.Reason
		wantReason *string
	}{
		{"finishで達成したとき、outcomeを返し、reasonを省略する", run.Achieved, "", nil},
		{"finishで達成できないとき、outcomeとreasonを返す", run.Unachievable, run.ReasonNotOffered, new("not-offered")},
		{"finishで一部のみを達成したとき、outcomeとreasonを返す", run.PartiallyAchieved, run.ReasonUnknown, new("unknown")},
	}
	for _, tt := range finishTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			a := actionOf(t, run.ActionSpec{Type: run.Finish, Message: "結果をお伝えします", Outcome: tt.outcome, Reason: tt.reason})
			h := newRouter(t, &fakeUsecase{action: a})

			// act
			rec := post(h, path, body)

			// assert
			got := decodeResponse(t, rec).Action
			if got.Type != "finish" || got.Outcome == nil || *got.Outcome != string(tt.outcome) {
				t.Fatalf("body = %s", rec.Body)
			}
			if (got.Reason == nil) != (tt.wantReason == nil) || (got.Reason != nil && *got.Reason != *tt.wantReason) {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}
}

func TestRouter_CORS(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		origin string
		want   string
	}{
		{"許可したオリジンのとき、Access-Control-Allow-Originを返す", "https://shop.example", "https://shop.example"},
		{"許可していないオリジンのとき、Access-Control-Allow-Originを返さない", "https://evil.example", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{})
			req := httptest.NewRequest(http.MethodOptions, "/runs", nil)
			req.Header.Set("Origin", tt.origin)
			rec := httptest.NewRecorder()

			// act
			h.ServeHTTP(rec, req)

			// assert
			got := rec.Header().Get("Access-Control-Allow-Origin")
			if got != tt.want {
				t.Fatalf("Access-Control-Allow-Origin = %q", got)
			}
			if vary := rec.Header().Get("Vary"); vary != "Origin" {
				t.Fatalf("Vary = %q", vary)
			}
		})
	}

	t.Run("許可したオリジンのプリフライトのとき、204と許可するメソッドとヘッダーとキャッシュの時間を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{})
		req := httptest.NewRequest(http.MethodOptions, "/runs", nil)
		req.Header.Set("Origin", "https://shop.example")
		rec := httptest.NewRecorder()

		// act
		h.ServeHTTP(rec, req)

		// assert
		if rec.Code != http.StatusNoContent {
			t.Fatalf("code = %d", rec.Code)
		}
		want := map[string]string{
			"Access-Control-Allow-Methods":  "POST",
			"Access-Control-Allow-Headers":  "Content-Type, Idempotency-Key",
			"Access-Control-Expose-Headers": "Retry-After",
			"Access-Control-Max-Age":        "600",
		}
		for name, v := range want {
			if got := rec.Header().Get(name); got != v {
				t.Fatalf("%s = %q, want %q", name, got, v)
			}
		}
	})

	originTests := []struct {
		name string
		err  error
		want int
	}{
		{"許可したオリジンからPOSTしたとき、返答にAccess-Control-Allow-Originを付ける", nil, http.StatusOK},
		{"許可したオリジンからのPOSTが失敗したとき、エラーの返答にもAccess-Control-Allow-Originを付ける", run.ErrNotFound, http.StatusNotFound},
	}
	for _, tt := range originTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{action: clickAction(t), err: tt.err})
			req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(validBody))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://shop.example")
			req.Header.Set(idempotency.HeaderName, testKey)
			rec := httptest.NewRecorder()

			// act
			h.ServeHTTP(rec, req)

			// assert
			if rec.Code != tt.want || rec.Header().Get("Access-Control-Allow-Origin") != "https://shop.example" {
				t.Fatalf("code = %d, Access-Control-Allow-Origin = %q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
			}
		})
	}
}

func TestRouter_Panic(t *testing.T) {
	t.Run("処理がpanicしたとき、500のproblemを返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{panics: true})

		// act
		rec := post(h, "/runs", validBody)

		// assert
		if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("code = %d, Content-Type = %q", rec.Code, rec.Header().Get("Content-Type"))
		}
	})
}

func TestRouter_Idempotency(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		key      string
		wantCode int
		wantType string
	}{
		{"キーがないとき、400を返す", "", http.StatusBadRequest, "/problems/idempotency-key-missing"},
		{"キーがUUIDの形でないとき、400を返す", "k1", http.StatusBadRequest, "/problems/idempotency-key-invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{action: clickAction(t)})
			req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(validBody))
			req.Header.Set("Content-Type", "application/json")
			if tt.key != "" {
				req.Header.Set(idempotency.HeaderName, tt.key)
			}
			rec := httptest.NewRecorder()

			// act
			h.ServeHTTP(rec, req)

			// assert
			var got struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.wantCode || got.Type != tt.wantType {
				t.Fatalf("code = %d, type = %q", rec.Code, got.Type)
			}
		})
	}
}

func TestRouter_IdempotencyFailure(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		store    *passStore
		wantCode int
		wantType string
	}{
		{"同じキーの処理中のとき、409を返す", &passStore{outcome: idempotency.Outcome{State: idempotency.InProgress}}, http.StatusConflict, "/problems/request-in-progress"},
		{"同じキーで本文が違うとき、422を返す", &passStore{outcome: idempotency.Outcome{State: idempotency.Mismatch}}, http.StatusUnprocessableEntity, "/problems/idempotency-key-reused"},
		{"保存先が利用できないとき、500を返す", &passStore{beginErr: errors.New("down")}, http.StatusInternalServerError, "/problems/internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouterWithStore(t, &fakeUsecase{action: clickAction(t)}, tt.store)

			// act
			rec := post(h, "/runs", validBody)

			// assert
			if rec.Code != tt.wantCode || problemType(t, rec) != tt.wantType {
				t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
			}
		})
	}

	t.Run("本文を読み込めないとき、400を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t)})
		req := httptest.NewRequest(http.MethodPost, "/runs", errReader{})
		req.Header.Set(idempotency.HeaderName, testKey)
		rec := httptest.NewRecorder()

		// act
		h.ServeHTTP(rec, req)

		// assert
		if rec.Code != http.StatusBadRequest || problemType(t, rec) != "/problems/invalid-request" {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
		}
	})
}

// errReader は、読み込むと必ず失敗する本文を表す。
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestRouter_Routing(t *testing.T) {
	// arrange
	tests := []struct {
		name      string
		method    string
		path      string
		wantCode  int
		wantType  string
		wantAllow string
	}{
		{"未知のパスのとき、保存先を使わずに404を返す", http.MethodPost, "/nope", http.StatusNotFound, "/problems/not-found", ""},
		{"APIのパスにメソッドが合わないとき、405とAllowを返す", http.MethodGet, "/runs", http.StatusMethodNotAllowed, "/problems/method-not-allowed", "POST"},
		{"APIでないパスにPOSTしたとき、保存先を使わずに405を返す", http.MethodPost, "/healthz", http.StatusMethodNotAllowed, "/problems/method-not-allowed", "GET"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			store := &passStore{}
			h := newRouterWithStore(t, &fakeUsecase{action: clickAction(t)}, store)
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(validBody))
			req.Header.Set(idempotency.HeaderName, testKey)
			rec := httptest.NewRecorder()

			// act
			h.ServeHTTP(rec, req)

			// assert
			if rec.Code != tt.wantCode || problemType(t, rec) != tt.wantType || rec.Header().Get("Allow") != tt.wantAllow {
				t.Fatalf("code = %d, Allow = %q, body = %s", rec.Code, rec.Header().Get("Allow"), rec.Body)
			}
			if store.beginCount() != 0 {
				t.Fatalf("begins = %d", store.beginCount())
			}
		})
	}

	t.Run("healthzのとき、キーがなくても204を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{})
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()

		// act
		h.ServeHTTP(rec, req)

		// assert
		if rec.Code != http.StatusNoContent {
			t.Fatalf("code = %d", rec.Code)
		}
	})
}

func TestRouter_ResponseWriteFailure(t *testing.T) {
	t.Run("返答の書き込みに失敗したとき、追加で書き込まず、元の返答を保存する", func(t *testing.T) {
		// arrange
		store := &passStore{}
		h := newRouterWithStore(t, &fakeUsecase{action: clickAction(t)}, store)
		req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(validBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(idempotency.HeaderName, testKey)
		w := &brokenWriter{header: http.Header{}}

		// act
		h.ServeHTTP(w, req)

		// assert
		if len(w.statuses) != 1 || w.statuses[0] != http.StatusOK || w.writes != 1 {
			t.Fatalf("statuses = %v, writes = %d", w.statuses, w.writes)
		}
		if len(store.completed) != 1 || store.completed[0].ContentType != "application/json" || !strings.Contains(string(store.completed[0].Body), testRunID) || strings.Contains(string(store.completed[0].Body), "problems") {
			t.Fatalf("completed = %+v", store.completed)
		}
	})
}

// brokenWriter は、本文の書き込みが必ず失敗し、書き込もうとした回数を保持する http.ResponseWriter を表す。
type brokenWriter struct {
	header   http.Header
	statuses []int
	writes   int
}

func (w *brokenWriter) Header() http.Header { return w.header }

func (w *brokenWriter) WriteHeader(status int) { w.statuses = append(w.statuses, status) }

func (w *brokenWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("connection reset")
}
