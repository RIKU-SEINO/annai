package run_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestRestoreStep(t *testing.T) {
	// arrange
	target := 1
	tests := []struct {
		name       string
		url        string
		format     string
		targetText string
		decision   func(t *testing.T) run.Decision
		result     run.StepResult
		answer     run.Answer
		want       error
	}{
		{"結果を受信しているとき、Stepを生成する", "https://example.com/a", "page-agent/1", "契約情報", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &target, "") }, run.Done, run.Answer{}, nil},
		{"結果をまだ受信していないとき、Stepを生成する", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, "", run.Answer{}, nil},
		{"操作が空のとき、ErrInvalidActionを返す", "https://example.com/a", "page-agent/1", "", func(*testing.T) run.Decision { return run.Decision{} }, "", run.Answer{}, run.ErrInvalidAction},
		{"要素のインデックスがあるのに要素の文言がないとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &target, "") }, "", run.Answer{}, run.ErrInvalidInput},
		{"要素のインデックスがないのに要素の文言があるとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "契約情報", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, "", run.Answer{}, run.ErrInvalidInput},
		{"URLがhttpでもhttpsでもないとき、ErrInvalidInputを返す", "ftp://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, "", run.Answer{}, run.ErrInvalidInput},
		{"未知の取得形式のとき、ErrInvalidInputを返す", "https://example.com/a", "unknown/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, "", run.Answer{}, run.ErrInvalidInput},
		{"askの回答があるとき、Stepを生成する", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, run.Done, mustOptionAnswer(t, 0), nil},
		{"ask以外に回答があるとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Back, nil, "") }, run.Done, mustOptionAnswer(t, 0), run.ErrInvalidInput},
		{"選択肢にない番号の回答のとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, run.Done, mustOptionAnswer(t, 2), run.ErrInvalidInput},
		{"結果がないのに回答があるとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, "", mustOptionAnswer(t, 0), run.ErrInvalidInput},
		{"未知の結果のとき、ErrInvalidInputを返す", "https://example.com/a", "page-agent/1", "", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, "unknown", run.Answer{}, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.RestoreStep(run.StoredStep{URL: tt.url, Title: "題", Format: tt.format, TargetText: tt.targetText, Decision: tt.decision(t), Result: tt.result, Answer: tt.answer})

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRestoreStep_note(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		note string
		want error
	}{
		{"メモが上限の文字数のとき、Stepを生成する", strings.Repeat("あ", run.MaxNoteLength), nil},
		{"メモが上限の文字数を超えるとき、ErrInvalidActionを返す", strings.Repeat("あ", run.MaxNoteLength+1), run.ErrInvalidAction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			decision := mustDecision(t, run.Back, nil, "")
			decision.Note = tt.note

			// act
			_, err := run.RestoreStep(run.StoredStep{URL: "https://example.com/a", Title: "題", Format: "page-agent/1", Decision: decision})

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseStepResult(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		in   string
		want run.StepResult
		err  error
	}{
		{"doneのとき、Doneを返す", "done", run.Done, nil},
		{"skippedのとき、Skippedを返す", "skipped", run.Skipped, nil},
		{"failedのとき、Failedを返す", "failed", run.Failed, nil},
		{"未知の値のとき、ErrInvalidInputを返す", "unknown", "", run.ErrInvalidInput},
		{"空のとき、ErrInvalidInputを返す", "", "", run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got, err := run.ParseStepResult(tt.in)

			// assert
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("got = %q, err = %v", got, err)
			}
		})
	}
}
