package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRecoverPanic(t *testing.T) {
	t.Run("書き込んだ後にpanicしたとき、500を追加で書き込まない", func(t *testing.T) {
		// arrange
		h := recoverPanic(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			panic("boom")
		}))
		rec := httptest.NewRecorder()

		// act
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/runs", nil))

		// assert
		if rec.Code != http.StatusOK || rec.Body.String() != "partial" {
			t.Fatalf("code = %d, body = %s", rec.Code, rec.Body)
		}
	})

	t.Run("http.ErrAbortHandlerでpanicしたとき、再度panicする", func(t *testing.T) {
		// arrange
		h := recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}))
		var recovered any

		// act
		func() {
			defer func() { recovered = recover() }()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/runs", nil))
		}()

		// assert
		if err, ok := recovered.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Fatalf("recovered = %v", recovered)
		}
	})
}
