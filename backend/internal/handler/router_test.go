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
)

type fakeUsecase struct {
	action run.Action
	// result と answer は、ContinueRun が受け取った結果と回答を表す。
	result run.StepResult
	answer run.Answer
	err    error
	panics bool
	// waits が true の場合は、context が終了するまで待ってから、そのエラーを返す。
	waits bool
}

func (f *fakeUsecase) StartRun(ctx context.Context, _ string, _ run.Page) (run.ID, run.Action, error) {
	if f.panics {
		panic("boom")
	}
	if f.waits {
		<-ctx.Done()
		return "", run.Action{}, ctx.Err()
	}
	return testRunID, f.action, f.err
}

func (f *fakeUsecase) ContinueRun(_ context.Context, _ run.ID, result run.StepResult, answer run.Answer, _ run.Page) (run.Action, error) {
	f.result, f.answer = result, answer
	return f.action, f.err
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
	req.Header.Set(idempotency.HeaderName, "7b9e2c1a-4f3d-4e8a-9c2b-1d5e6f7a8b9c")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func clickAction(t *testing.T) run.Action {
	t.Helper()
	target := 3
	a, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Label: "ここを押す", Message: "契約情報から変えられます"})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRouter_StartRun(t *testing.T) {
	t.Run("操作を判断したとき、200でrun_idと操作を返し、値のないフィールドを省略する", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t)})

		// act
		rec := post(h, "/runs", validBody)

		// assert
		if rec.Code != http.StatusOK {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
		}
		var got struct {
			RunID  string `json:"run_id"`
			Action struct {
				Type   string          `json:"type"`
				Target int             `json:"target"`
				Value  json.RawMessage `json:"value"`
			} `json:"action"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.RunID != testRunID || got.Action.Type != "click" || got.Action.Target != 3 {
			t.Fatalf("body = %s", rec.Body)
		}
		if strings.Contains(rec.Body.String(), "note") {
			t.Fatalf("メモが返答に含まれている: %s", rec.Body)
		}
		if got.Action.Value != nil {
			t.Fatalf("値のないフィールドが省略されていない: %s", rec.Body)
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
			var got struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Type != tt.wantType {
				t.Fatalf("type = %q", got.Type)
			}
			if tt.err != nil && strings.Contains(rec.Body.String(), tt.err.Error()) {
				t.Fatalf("返答にエラーの文が含まれる: %s", rec.Body)
			}
		})
	}
}

func TestRouter_ContinueRun(t *testing.T) {
	// arrange
	body := `{"result":"done","page":{"url":"https://example.com/b","title":"契約情報","format":"page-agent/1","content":"[3]<a >変更 />"}}`

	t.Run("run_idがUUIDの形でないとき、処理を呼ばずに404を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t)})

		// act
		rec := post(h, "/runs/run-1/steps", body)

		// assert
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "/problems/run-not-found") {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Runが見つからないとき、404を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{err: run.ErrNotFound})

		// act
		rec := post(h, "/runs/"+testRunID+"/steps", body)

		// assert
		if rec.Code != http.StatusNotFound {
			t.Fatalf("code = %d", rec.Code)
		}
	})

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
			rec := post(h, "/runs/"+testRunID+"/steps", body)

			// assert
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != tt.want {
				t.Fatalf("code = %d, Retry-After = %q", rec.Code, rec.Header().Get("Retry-After"))
			}
		})
	}

	t.Run("終了したRunを続けようとしたとき、409のrun-endedを返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{err: run.ErrRunEnded})

		// act
		rec := post(h, "/runs/"+testRunID+"/steps", body)

		// assert
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "/problems/run-ended") {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	answerTests := []struct {
		name   string
		answer string
		want   func(t *testing.T, a run.Answer)
	}{
		{"選択肢の番号で回答したとき、その番号を渡す", `{"option":1}`, func(t *testing.T, a run.Answer) {
			if i, ok := a.Option(); !ok || i != 1 {
				t.Fatalf("answer = %+v", a)
			}
		}},
		{"自由記述で回答したとき、その文を渡す", `{"text":"両方"}`, func(t *testing.T, a run.Answer) {
			if a.Text() != "両方" {
				t.Fatalf("answer = %+v", a)
			}
		}},
	}
	for _, tt := range answerTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			uc := &fakeUsecase{action: clickAction(t)}
			h := newRouter(t, uc)

			// act
			rec := post(h, "/runs/"+testRunID+"/steps", strings.Replace(body, `"result":"done"`, `"result":"done","answer":`+tt.answer, 1))

			// assert
			if rec.Code != http.StatusOK {
				t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
			}
			tt.want(t, uc.answer)
		})
	}

	badAnswerTests := []struct {
		name   string
		answer string
	}{
		{"選択肢の番号と自由記述の文の両方があるとき、400を返す", `{"option":0,"text":"両方"}`},
		{"どちらもないとき、400を返す", `{}`},
		{"選択肢の番号が負のとき、400を返す", `{"option":-1}`},
		{"自由記述の文が空白のみのとき、400を返す", `{"text":" "}`},
	}
	for _, tt := range badAnswerTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			h := newRouter(t, &fakeUsecase{action: clickAction(t)})

			// act
			rec := post(h, "/runs/"+testRunID+"/steps", strings.Replace(body, `"result":"done"`, `"result":"done","answer":`+tt.answer, 1))

			// assert
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "/problems/invalid-request") {
				t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("askの選択肢を返すとき、文言と説明を返す", func(t *testing.T) {
		// arrange
		a, err := run.NewAction(run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "契約者の住所", Description: "契約書の宛先"}, {Label: "送付先"}}})
		if err != nil {
			t.Fatal(err)
		}
		h := newRouter(t, &fakeUsecase{action: a})

		// act
		rec := post(h, "/runs/"+testRunID+"/steps", body)

		// assert
		want := `"options":[{"description":"契約書の宛先","label":"契約者の住所"},{"label":"送付先"}]`
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("結果がskippedのとき、そのまま渡す", func(t *testing.T) {
		// arrange
		uc := &fakeUsecase{action: clickAction(t)}
		h := newRouter(t, uc)

		// act
		rec := post(h, "/runs/"+testRunID+"/steps", strings.Replace(body, `"done"`, `"skipped"`, 1))

		// assert
		if rec.Code != http.StatusOK || uc.result != run.Skipped {
			t.Fatalf("code = %d, result = %q", rec.Code, uc.result)
		}
	})

	t.Run("未知の結果のとき、400を返す", func(t *testing.T) {
		// arrange
		h := newRouter(t, &fakeUsecase{action: clickAction(t)})

		// act
		rec := post(h, "/runs/"+testRunID+"/steps", strings.Replace(body, `"done"`, `"maybe"`, 1))

		// assert
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code = %d", rec.Code)
		}
	})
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
