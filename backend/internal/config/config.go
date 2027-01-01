// Package config は、環境変数から設定を起動時に1回のみ読み込む。
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

// LLMProvider は、次の操作を判断する Navigator の実装の種類を表す。
type LLMProvider string

const (
	// Anthropic は、Claude API を呼び出す実装を表す。
	Anthropic LLMProvider = "anthropic"
	// Stub は、LLM を呼び出さずに固定の操作を返す実装を表す。
	Stub LLMProvider = "stub"
)

// Config は、API サーバーの設定を表す。
type Config struct {
	Addr               string
	LLMProvider        LLMProvider
	LLMAPIKey          Secret
	LLMModel           string
	LLMEffort          string
	LLMTimeout         time.Duration
	RequestTimeout     time.Duration
	DynamoDB           DynamoDB
	IdempotencyLockTTL time.Duration
	CORSAllowedOrigins []string
}

// DynamoDB は、DynamoDB のエンドポイントとテーブルの名前を表す。
type DynamoDB struct {
	Endpoint         string
	RunsTable        string
	StepsTable       string
	IdempotencyTable string
}

// Load は、環境変数から Config を生成する。
func Load() (Config, error) {
	return load(os.Getenv)
}

// load は、getenv で読んだ値から Config を生成する。
func load(getenv func(string) string) (Config, error) {
	r := &reader{getenv: getenv}
	cfg := Config{
		Addr:               r.str("ADDR", ":8080"),
		LLMProvider:        LLMProvider(r.str("LLM_PROVIDER", string(Anthropic))),
		LLMAPIKey:          NewSecret(r.str("LLM_API_KEY", "")),
		LLMModel:           r.str("LLM_MODEL", "claude-sonnet-5-6"),
		LLMEffort:          r.str("LLM_EFFORT", "medium"),
		LLMTimeout:         r.duration("LLM_TIMEOUT", "60s"),
		RequestTimeout:     r.duration("REQUEST_TIMEOUT", "100s"),
		DynamoDB:           loadDynamoDB(r),
		IdempotencyLockTTL: r.duration("IDEMPOTENCY_LOCK_TTL", "120s"),
		CORSAllowedOrigins: r.origins("CORS_ALLOWED_ORIGINS"),
	}
	errs := append(r.errs, validateLLM(cfg)...)
	errs = append(errs, validateTimeouts(cfg)...)
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadDynamoDB は、環境変数から DynamoDB の設定のみを生成する。
func LoadDynamoDB() DynamoDB {
	return loadDynamoDB(&reader{getenv: os.Getenv})
}

// loadDynamoDB は、r で読んだ値から DynamoDB を生成する。
func loadDynamoDB(r *reader) DynamoDB {
	return DynamoDB{
		Endpoint:         r.str("DYNAMODB_ENDPOINT", ""),
		RunsTable:        r.str("RUNS_TABLE", "annai-runs"),
		StepsTable:       r.str("STEPS_TABLE", "annai-steps"),
		IdempotencyTable: r.str("IDEMPOTENCY_TABLE", "annai-idempotency"),
	}
}

// reader は、環境変数を読み込み、読み込めなかった値のエラーを保持する型を表す。
type reader struct {
	getenv func(string) string
	errs   []error
}

// str は、key の値を返す。
func (r *reader) str(key, fallback string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}
	return fallback
}

// duration は、key の値を time.Duration として返す。
func (r *reader) duration(key, fallback string) time.Duration {
	d, err := time.ParseDuration(r.str(key, fallback))
	if err != nil || d <= 0 {
		r.errs = append(r.errs, &Error{Key: key, Reason: "must be a positive duration"})
	}
	return d
}

// origins は、key の値を、カンマで区切ったオリジンの並びとして返す。
func (r *reader) origins(key string) []string {
	var origins []string
	for o := range strings.SplitSeq(r.getenv(key), ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if !isOrigin(o) {
			r.errs = append(r.errs, &Error{Key: key, Reason: fmt.Sprintf("must be origins like https://example.com, got %q", o)})
			continue
		}
		origins = append(origins, o)
	}
	return origins
}

// defaultPorts は、スキームごとの、ブラウザが Origin ヘッダーで省略するポートを表す。
var defaultPorts = map[string]string{"http": "80", "https": "443"}

// isOrigin は、s がブラウザの送る Origin ヘッダーと同じ形のオリジンかどうかを返す。
func isOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	defaultPort, ok := defaultPorts[u.Scheme]
	return ok && u.Hostname() != "" && s == u.Scheme+"://"+u.Host &&
		u.Host == strings.ToLower(u.Host) && !strings.HasSuffix(u.Host, ":") && u.Port() != defaultPort
}

// validateTimeouts は、タイムアウトの設定どうしの関係のエラーを返す。
func validateTimeouts(cfg Config) []error {
	if cfg.LLMTimeout <= 0 || cfg.RequestTimeout <= 0 || cfg.IdempotencyLockTTL <= 0 {
		return nil
	}
	var errs []error
	if cfg.LLMTimeout > cfg.RequestTimeout {
		errs = append(errs, &Error{Key: "LLM_TIMEOUT", Reason: "must not exceed REQUEST_TIMEOUT"})
	}
	if cfg.RequestTimeout >= cfg.IdempotencyLockTTL {
		errs = append(errs, &Error{Key: "IDEMPOTENCY_LOCK_TTL", Reason: "must be longer than REQUEST_TIMEOUT"})
	}
	return errs
}

// validateLLM は、LLM の設定のエラーを返す。
func validateLLM(cfg Config) []error {
	switch cfg.LLMProvider {
	case Anthropic:
		if cfg.LLMAPIKey.IsEmpty() {
			return []error{&Error{Key: "LLM_API_KEY", Reason: "required (set LLM_PROVIDER=stub to run without a key)"}}
		}
	case Stub:
	default:
		return []error{&Error{Key: "LLM_PROVIDER", Reason: fmt.Sprintf("must be anthropic or stub, got %q", cfg.LLMProvider)}}
	}
	return nil
}
