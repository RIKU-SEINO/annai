package idempotency_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
)

type record struct {
	hash        string
	done        bool
	response    idempotency.Response
	token       string
	lockedUntil time.Time
	expiresAt   time.Time
}

// memoryStore は、Store のインターフェースの契約どおりに動作する、テスト用の保存先を表す。
type memoryStore struct {
	mu          sync.Mutex
	records     map[string]record
	beginErr    error
	completeErr error
	releaseErr  error
}

func newMemoryStore() *memoryStore { return &memoryStore{records: map[string]record{}} }

func (s *memoryStore) Begin(_ context.Context, key, hash string, lock idempotency.Lock, now time.Time) (idempotency.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.beginErr != nil {
		return idempotency.Outcome{}, s.beginErr
	}
	rec, ok := s.records[key]
	expired := ok && rec.done && !now.Before(rec.expiresAt)
	lockGone := ok && !rec.done && !now.Before(rec.lockedUntil)
	if !ok || expired || lockGone {
		s.records[key] = record{hash: hash, token: lock.Token, lockedUntil: lock.Until}
		return idempotency.Outcome{State: idempotency.Started}, nil
	}
	switch {
	case rec.hash != hash:
		return idempotency.Outcome{State: idempotency.Mismatch}, nil
	case rec.done:
		return idempotency.Outcome{State: idempotency.Replay, Response: copyResponse(rec.response)}, nil
	default:
		return idempotency.Outcome{State: idempotency.InProgress}, nil
	}
}

// Complete は、本番の実装と同じく、token のロックのみを返答に置き換える。
func (s *memoryStore) Complete(_ context.Context, key, token string, resp idempotency.Response, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.completeErr != nil {
		return s.completeErr
	}
	rec, ok := s.records[key]
	if !ok || rec.done || rec.token != token {
		return idempotency.ErrLockLost
	}
	rec.done, rec.response, rec.expiresAt = true, copyResponse(resp), expiresAt
	s.records[key] = rec
	return nil
}

// Release は、本番の実装と同じく、token のロックのみを解放する。
func (s *memoryStore) Release(_ context.Context, key, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.releaseErr != nil {
		return s.releaseErr
	}
	rec, ok := s.records[key]
	if !ok || rec.done || rec.token != token {
		return idempotency.ErrLockLost
	}
	delete(s.records, key)
	return nil
}

// copyResponse は、本文をコピーした resp を返す。
func copyResponse(resp idempotency.Response) idempotency.Response {
	resp.Body = bytes.Clone(resp.Body)
	return resp
}

func (s *memoryStore) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

// key1 は、テストで使うキーを表す。
const key1 = "7b9e2c1a-4f3d-4e8a-9c2b-1d5e6f7a8b9c"

var start = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// failureStatus は、テストで Failure ごとに書き込むステータスを表す。
var failureStatus = map[idempotency.Failure]int{
	idempotency.FailureKeyMissing:   http.StatusBadRequest,
	idempotency.FailureKeyInvalid:   http.StatusBadRequest,
	idempotency.FailureBodyInvalid:  http.StatusBadRequest,
	idempotency.FailureBodyTooLarge: http.StatusRequestEntityTooLarge,
	idempotency.FailureInProgress:   http.StatusConflict,
	idempotency.FailureMismatch:     http.StatusUnprocessableEntity,
	idempotency.FailureInternal:     http.StatusInternalServerError,
}

type env struct {
	store    *memoryStore
	now      time.Time
	calls    int
	status   int
	bodies   []string
	during   func()
	after    func(w http.ResponseWriter)
	panics   bool
	failures []idempotency.Failure
	handler  http.Handler
}

func newEnv() *env {
	e := &env{store: newMemoryStore(), now: start, status: http.StatusOK}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.calls++
		n := e.calls
		body, _ := io.ReadAll(r.Body)
		e.bodies = append(e.bodies, string(body))
		if e.during != nil {
			during := e.during
			e.during = nil
			during()
		}
		if e.panics {
			panic("boom")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(e.status)
		_, _ = w.Write([]byte(`{"n":` + strconv.Itoa(n) + `}`))
		if e.after != nil {
			e.after(w)
		}
	})
	e.handler = idempotency.Middleware(e.store, idempotency.Options{
		Now:         func() time.Time { return e.now },
		LockTTL:     2 * time.Minute,
		ResponseTTL: time.Hour,
		WriteError: func(w http.ResponseWriter, _ *http.Request, f idempotency.Failure) {
			e.failures = append(e.failures, f)
			w.WriteHeader(failureStatus[f])
		},
	})(next)
	return e
}

func (e *env) send(method, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set(idempotency.HeaderName, key)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *env) post(key, body string) *httptest.ResponseRecorder {
	return e.send(http.MethodPost, "/runs", key, body)
}

func TestMiddleware_Failure(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		key  string
		body string
		want idempotency.Failure
	}{
		{"キーがないとき、FailureKeyMissingを書き込み、処理しない", "", `{}`, idempotency.FailureKeyMissing},
		{"キーがUUIDの形でないとき、FailureKeyInvalidを書き込み、処理しない", "k1", `{}`, idempotency.FailureKeyInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			e := newEnv()

			// act
			rec := e.post(tt.key, tt.body)

			// assert
			if len(e.failures) != 1 || e.failures[0] != tt.want || rec.Code != failureStatus[tt.want] || e.calls != 0 {
				t.Fatalf("failures = %v, code = %d, calls = %d", e.failures, rec.Code, e.calls)
			}
		})
	}
}

func TestMiddleware_bodyTooLarge(t *testing.T) {
	t.Run("本文がMaxBytesReaderの上限を超えるとき、FailureBodyTooLargeを書き込み、ロックを残さず処理しない", func(t *testing.T) {
		// arrange
		e := newEnv()
		req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(`{"a":"bcdef"}`))
		req.Header.Set(idempotency.HeaderName, key1)
		rec := httptest.NewRecorder()
		req.Body = http.MaxBytesReader(rec, req.Body, 4)

		// act
		e.handler.ServeHTTP(rec, req)

		// assert
		if len(e.failures) != 1 || e.failures[0] != idempotency.FailureBodyTooLarge || rec.Code != http.StatusRequestEntityTooLarge || e.calls != 0 {
			t.Fatalf("failures = %v, code = %d, calls = %d", e.failures, rec.Code, e.calls)
		}
		if len(e.store.records) != 0 {
			t.Fatalf("records = %v", e.store.records)
		}
	})
}

func TestMiddleware(t *testing.T) {
	t.Run("初めてのキーのとき、本文を読み込める状態で処理に渡す", func(t *testing.T) {
		// arrange
		e := newEnv()

		// act
		e.post(key1, `{"a":1}`)

		// assert
		if len(e.bodies) != 1 || e.bodies[0] != `{"a":1}` {
			t.Fatalf("bodies = %v", e.bodies)
		}
	})

	t.Run("POSTでないとき、キーがなくても処理に渡す", func(t *testing.T) {
		// arrange
		e := newEnv()

		// act
		rec := e.send(http.MethodGet, "/healthz", "", "")

		// assert
		if rec.Code != http.StatusOK || e.calls != 1 {
			t.Fatalf("code = %d, calls = %d", rec.Code, e.calls)
		}
	})

	t.Run("同じキーの処理が完了しているとき、保存した返答を返して処理しない", func(t *testing.T) {
		// arrange
		e := newEnv()
		first := e.post(key1, `{"a":1}`)

		// act
		second := e.post(key1, `{"a":1}`)

		// assert
		if e.calls != 1 {
			t.Fatalf("calls = %d, want 1", e.calls)
		}
		if second.Code != first.Code || second.Body.String() != first.Body.String() || second.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
			t.Fatalf("second = %d %q %s, first = %d %q %s", second.Code, second.Header().Get("Content-Type"), second.Body, first.Code, first.Header().Get("Content-Type"), first.Body)
		}
	})

	t.Run("同じキーで本文が違うとき、FailureMismatchを書き込む", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.post(key1, `{"a":1}`)

		// act
		rec := e.post(key1, `{"a":2}`)

		// assert
		if rec.Code != http.StatusUnprocessableEntity || e.failures[0] != idempotency.FailureMismatch {
			t.Fatalf("code = %d, failures = %v", rec.Code, e.failures)
		}
	})

	t.Run("同じキーを別のパスに送ったとき、別のリクエストとして処理する", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.post(key1, `{"a":1}`)

		// act
		rec := e.send(http.MethodPost, "/runs/run-1/steps", key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusOK || e.calls != 2 {
			t.Fatalf("code = %d, calls = %d", rec.Code, e.calls)
		}
	})

	t.Run("同じキーが処理中のとき、FailureInProgressを書き込む", func(t *testing.T) {
		// arrange
		e := newEnv()
		var second *httptest.ResponseRecorder
		e.during = func() { second = e.post(key1, `{"a":1}`) }

		// act
		e.post(key1, `{"a":1}`)

		// assert
		if second.Code != http.StatusConflict || e.failures[0] != idempotency.FailureInProgress {
			t.Fatalf("code = %d, failures = %v", second.Code, e.failures)
		}
	})

	t.Run("ロックの有効期限が過ぎたとき、再度処理する", func(t *testing.T) {
		// arrange
		e := newEnv()
		var second *httptest.ResponseRecorder
		e.during = func() {
			e.now = start.Add(2 * time.Minute)
			second = e.post(key1, `{"a":1}`)
		}

		// act
		e.post(key1, `{"a":1}`)

		// assert
		if second.Code != http.StatusOK || e.calls != 2 {
			t.Fatalf("code = %d, calls = %d", second.Code, e.calls)
		}
	})

	t.Run("ロックの有効期限が過ぎた後に前のリクエストが完了したとき、後のリクエストの返答を保持する", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.during = func() {
			e.now = start.Add(2 * time.Minute)
			e.post(key1, `{"a":1}`)
		}
		e.post(key1, `{"a":1}`)

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Body.String() != `{"n":2}` || e.calls != 2 {
			t.Fatalf("body = %s, calls = %d", rec.Body.String(), e.calls)
		}
	})

	t.Run("ロックの有効期限が過ぎた後に前のリクエストが失敗したとき、後のリクエストの返答を削除しない", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.during = func() {
			e.now = start.Add(2 * time.Minute)
			e.post(key1, `{"a":1}`)
			e.status = http.StatusBadGateway
		}
		e.post(key1, `{"a":1}`)
		e.status = http.StatusOK

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Body.String() != `{"n":2}` || e.calls != 2 {
			t.Fatalf("body = %s, calls = %d", rec.Body.String(), e.calls)
		}
	})

	t.Run("処理が失敗したとき、保存せず、再送された場合は再度処理する", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.status = http.StatusBadGateway
		e.post(key1, `{"a":1}`)
		e.status = http.StatusOK

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusOK || e.calls != 2 {
			t.Fatalf("code = %d, calls = %d", rec.Code, e.calls)
		}
	})

	t.Run("処理がpanicしたとき、ロックを解放してから再度panicする", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.panics = true

		// act
		func() {
			defer func() { _ = recover() }()
			e.post(key1, `{"a":1}`)
		}()

		// assert
		if e.store.len() != 0 {
			t.Fatal("panic の後にロックが残っている")
		}
	})

	t.Run("保存した返答の有効期限が過ぎたとき、再度処理する", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.post(key1, `{"a":1}`)
		e.now = start.Add(time.Hour)

		// act
		e.post(key1, `{"a":1}`)

		// assert
		if e.calls != 2 {
			t.Fatalf("calls = %d, want 2", e.calls)
		}
	})

	t.Run("保存先から状態を読み込めないとき、FailureInternalを書き込み、処理しない", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.store.beginErr = errors.New("down")

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusInternalServerError || e.failures[0] != idempotency.FailureInternal || e.calls != 0 {
			t.Fatalf("code = %d, failures = %v, calls = %d", rec.Code, e.failures, e.calls)
		}
	})

	t.Run("返答の保存に失敗したとき、返答は変えない", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.store.completeErr = errors.New("down")

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusOK || rec.Body.String() != `{"n":1}` {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
		}
	})

	t.Run("ロックの解放に失敗したとき、返答は変えない", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.status = http.StatusBadGateway
		e.store.releaseErr = errors.New("down")

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("code = %d", rec.Code)
		}
	})

	t.Run("書き込んだ後にステータスとContent-Typeを変更したとき、最初に送信した返答を保存する", func(t *testing.T) {
		// arrange
		e := newEnv()
		e.after = func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusInternalServerError)
		}
		e.post(key1, `{"a":1}`)
		e.after = nil

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != `{"n":1}` || e.calls != 1 {
			t.Fatalf("code = %d, Content-Type = %q, body = %s, calls = %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body, e.calls)
		}
	})

	t.Run("クライアントへの書き込みに失敗したとき、返答を保存して、再送に同じ返答を返す", func(t *testing.T) {
		// arrange
		e := newEnv()
		req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(`{"a":1}`))
		req.Header.Set(idempotency.HeaderName, key1)
		e.handler.ServeHTTP(&brokenWriter{header: http.Header{}}, req)

		// act
		rec := e.post(key1, `{"a":1}`)

		// assert
		if rec.Code != http.StatusOK || rec.Body.String() != `{"n":1}` || e.calls != 1 {
			t.Fatalf("code = %d, body = %s, calls = %d", rec.Code, rec.Body, e.calls)
		}
	})
}

// brokenWriter は、本文の書き込みが必ず失敗する http.ResponseWriter を表す。
type brokenWriter struct {
	header http.Header
}

func (w *brokenWriter) Header() http.Header       { return w.header }
func (w *brokenWriter) WriteHeader(int)           {}
func (w *brokenWriter) Write([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestMiddleware_Options(t *testing.T) {
	writeError := func(http.ResponseWriter, *http.Request, idempotency.Failure) {}
	tests := []struct {
		name string
		opts idempotency.Options
	}{
		{"WriteErrorがないとき、panicする", idempotency.Options{LockTTL: time.Minute, ResponseTTL: time.Hour}},
		{"LockTTLが0のとき、panicする", idempotency.Options{ResponseTTL: time.Hour, WriteError: writeError}},
		{"ResponseTTLが0のとき、panicする", idempotency.Options{LockTTL: time.Minute, WriteError: writeError}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			var recovered bool

			// act
			func() {
				defer func() { recovered = recover() != nil }()
				idempotency.Middleware(newMemoryStore(), tt.opts)
			}()

			// assert
			if !recovered {
				t.Fatal("panic しなかった")
			}
		})
	}

	t.Run("Nowがないとき、現在時刻でロックを取得して処理する", func(t *testing.T) {
		// arrange
		calls := 0
		next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ })
		h := idempotency.Middleware(newMemoryStore(), idempotency.Options{LockTTL: time.Minute, ResponseTTL: time.Hour, WriteError: writeError})(next)
		req := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(`{}`))
		req.Header.Set(idempotency.HeaderName, key1)

		// act
		h.ServeHTTP(httptest.NewRecorder(), req)

		// assert
		if calls != 1 {
			t.Fatalf("calls = %d", calls)
		}
	})
}
