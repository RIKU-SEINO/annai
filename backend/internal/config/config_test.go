package config

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		env     map[string]string
		wantKey string
		check   func(t *testing.T, c Config)
	}{
		{"キーがあるとき、既定の値で読む", map[string]string{"LLM_API_KEY": "k"}, "", func(t *testing.T, c Config) {
			if c.LLMModel != "claude-sonnet-5-6" || c.LLMEffort != "medium" || c.Addr != ":8080" || c.IdempotencyLockTTL != 120*time.Second || c.LLMTimeout != 60*time.Second || c.RequestTimeout != 100*time.Second {
				t.Fatalf("cfg = %+v", c)
			}
			if c.DynamoDB != (DynamoDB{RunsTable: "annai-runs", IdempotencyTable: "annai-idempotency"}) {
				t.Fatalf("dynamodb = %+v", c.DynamoDB)
			}
		}},
		{"キーの前後に空白があるとき、除いて読む", map[string]string{"LLM_API_KEY": " k\n"}, "", func(t *testing.T, c Config) {
			if c.LLMAPIKey.Value() != "k" {
				t.Fatalf("key = %q", c.LLMAPIKey.Value())
			}
		}},
		{"anthropicでキーがないとき、エラーを返す", map[string]string{}, "LLM_API_KEY", nil},
		{"anthropicでキーが空白だけのとき、エラーを返す", map[string]string{"LLM_API_KEY": "  "}, "LLM_API_KEY", nil},
		{"stubのとき、キーがなくても読む", map[string]string{"LLM_PROVIDER": "stub"}, "", nil},
		{"知らないproviderのとき、エラーを返す", map[string]string{"LLM_PROVIDER": "x", "LLM_API_KEY": "k"}, "LLM_PROVIDER", nil},
		{"時間が読めないとき、エラーを返す", map[string]string{"LLM_API_KEY": "k", "LLM_TIMEOUT": "soon"}, "LLM_TIMEOUT", nil},
		{"時間が0のとき、エラーを返す", map[string]string{"LLM_API_KEY": "k", "LLM_TIMEOUT": "0s"}, "LLM_TIMEOUT", nil},
		{"時間が負のとき、エラーを返す", map[string]string{"LLM_API_KEY": "k", "IDEMPOTENCY_LOCK_TTL": "-1s"}, "IDEMPOTENCY_LOCK_TTL", nil},
		{"LLMの上限が全体の上限より長いとき、エラーを返す", map[string]string{"LLM_API_KEY": "k", "LLM_TIMEOUT": "101s"}, "LLM_TIMEOUT", nil},
		{"LLMの上限が全体の上限と同じとき、読む", map[string]string{"LLM_API_KEY": "k", "LLM_TIMEOUT": "100s"}, "", nil},
		{"ロックの期限が全体の上限と同じとき、エラーを返す", map[string]string{"LLM_API_KEY": "k", "IDEMPOTENCY_LOCK_TTL": "100s"}, "IDEMPOTENCY_LOCK_TTL", nil},
		{"CORSのオリジンが並んでいるとき、空白を除いて分ける", map[string]string{"LLM_API_KEY": "k", "CORS_ALLOWED_ORIGINS": "https://a.example, http://localhost:3000,"}, "", func(t *testing.T, c Config) {
			if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[1] != "http://localhost:3000" {
				t.Fatalf("origins = %v", c.CORSAllowedOrigins)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			c, err := load(func(k string) string { return tt.env[k] })

			// assert
			if tt.wantKey == "" && err != nil {
				t.Fatalf("err = %v", err)
			}
			if tt.wantKey != "" && !slices.Equal(errorKeys(err), []string{tt.wantKey}) {
				t.Fatalf("keys = %v, want %s: %v", errorKeys(err), tt.wantKey, err)
			}
			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}

// joinedError は、errors.Join でまとめたエラーを表す。
type joinedError interface {
	error
	Unwrap() []error
}

// errorKeys は、err にまとめられた Error の Key を並べて返す。
func errorKeys(err error) []string {
	var keys []string
	var walk func(error)
	walk = func(err error) {
		if joined, ok := errors.AsType[joinedError](err); ok {
			for _, e := range joined.Unwrap() {
				walk(e)
			}
			return
		}
		if cfgErr, ok := errors.AsType[*Error](err); ok {
			keys = append(keys, cfgErr.Key)
		}
	}
	walk(err)
	return keys
}

func TestLoad_Origins(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		origin string
	}{
		{"末尾に「/」があるとき", "https://a.example/"},
		{"パスがあるとき", "https://a.example/app"},
		{"クエリがあるとき", "https://a.example?x=1"},
		{"スキームがないとき", "a.example"},
		{"http/https以外のスキームのとき", "ftp://a.example"},
		{"ホストに大文字があるとき", "https://A.example"},
		{"スキームに大文字があるとき", "HTTPS://a.example"},
		{"httpsに既定のポートを書いたとき", "https://a.example:443"},
		{"httpに既定のポートを書いたとき", "http://a.example:80"},
		{"空のクエリがあるとき", "https://a.example?"},
		{"ポートが空のとき", "https://a.example:"},
	}
	for _, tt := range tests {
		t.Run(tt.name+"、CORS_ALLOWED_ORIGINSのErrorを返す", func(t *testing.T) {
			// arrange
			env := map[string]string{"LLM_API_KEY": "k", "CORS_ALLOWED_ORIGINS": tt.origin}

			// act
			_, err := load(func(k string) string { return env[k] })

			// assert
			if !slices.Equal(errorKeys(err), []string{"CORS_ALLOWED_ORIGINS"}) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	t.Run("既定でないポートがあるとき、読む", func(t *testing.T) {
		// arrange
		env := map[string]string{"LLM_API_KEY": "k", "CORS_ALLOWED_ORIGINS": "http://localhost:3000"}

		// act
		_, err := load(func(k string) string { return env[k] })

		// assert
		if err != nil {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestLoad_Error(t *testing.T) {
	t.Run("値が誤っているとき、環境変数の名前を持つ Error を返す", func(t *testing.T) {
		// arrange
		env := map[string]string{"LLM_API_KEY": "k", "LLM_TIMEOUT": "soon"}

		// act
		_, err := load(func(k string) string { return env[k] })

		// assert
		cfgErr, ok := errors.AsType[*Error](err)
		if !ok || cfgErr.Key != "LLM_TIMEOUT" {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("誤りが複数あるとき、すべてを返す", func(t *testing.T) {
		// arrange
		env := map[string]string{"LLM_TIMEOUT": "soon", "IDEMPOTENCY_LOCK_TTL": "0s"}

		// act
		_, err := load(func(k string) string { return env[k] })

		// assert
		got := errorKeys(err)
		slices.Sort(got)
		if want := []string{"IDEMPOTENCY_LOCK_TTL", "LLM_API_KEY", "LLM_TIMEOUT"}; !slices.Equal(got, want) {
			t.Fatalf("keys = %v, want %v", got, want)
		}
	})
}

func TestSecret(t *testing.T) {
	t.Run("文字列やログにしたとき、値を隠す", func(t *testing.T) {
		// arrange
		s := NewSecret("sk-secret")
		var log strings.Builder
		logger := slog.New(slog.NewJSONHandler(&log, nil))

		// act
		logger.Info("x", "key", s)
		out := fmt.Sprintf("%v %s %+v %#v", s, s, s, s) + log.String()

		// assert
		if strings.Contains(out, "sk-secret") {
			t.Fatalf("値が出ている: %s", out)
		}
		if s.Value() != "sk-secret" {
			t.Fatalf("Value = %q", s.Value())
		}
	})
}
