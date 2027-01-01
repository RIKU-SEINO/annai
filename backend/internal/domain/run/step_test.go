package run_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestRestoreStep(t *testing.T) {
	// arrange
	target := 1
	tests := []struct {
		name        string
		base        int
		event       func(t *testing.T) run.Event
		url         string
		format      string
		targetTexts []string
		decision    func(t *testing.T) run.Decision
		want        error
	}{
		{"clickに要素の文言が1つあるとき、Stepを生成する", 0, goalFunc, "https://example.com/a", "page-agent/1", []string{"契約情報"}, func(t *testing.T) run.Decision { return mustOperate(t, run.Click, &target, "") }, nil},
		{"backに要素の文言がないとき、Stepを生成する", 1, changedFunc, "https://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, nil},
		{"requestの枠で囲む要素と同じ数の要素の文言があるとき、Stepを生成する", 1, changedFunc, "https://example.com/a", "page-agent/1", []string{"契約情報", "変更する"}, func(t *testing.T) run.Decision { return mustRequest(t, 1, 12) }, nil},
		{"requestに枠で囲む要素も要素の文言もないとき、Stepを生成する", 1, changedFunc, "https://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustRequest(t) }, nil},
		{"操作が空のとき、ErrInvalidActionを返す", 0, goalFunc, "https://example.com/a", "page-agent/1", nil, func(*testing.T) run.Decision { return run.Decision{} }, run.ErrInvalidAction},
		{"出来事が空のとき、ErrInvalidInputを返す", 0, func(*testing.T) run.Event { return run.Event{} }, "https://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustRequest(t) }, run.ErrInvalidInput},
		{"最後に表示していたステップの番号が負のとき、ErrInvalidInputを返す", -1, changedFunc, "https://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustRequest(t) }, run.ErrInvalidInput},
		{"clickに要素の文言がないとき、ErrInvalidInputを返す", 0, goalFunc, "https://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustOperate(t, run.Click, &target, "") }, run.ErrInvalidInput},
		{"backに要素の文言があるとき、ErrInvalidInputを返す", 0, goalFunc, "https://example.com/a", "page-agent/1", []string{"契約情報"}, func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, run.ErrInvalidInput},
		{"requestの要素の文言が枠で囲む要素より少ないとき、ErrInvalidInputを返す", 0, goalFunc, "https://example.com/a", "page-agent/1", []string{"契約情報"}, func(t *testing.T) run.Decision { return mustRequest(t, 1, 12) }, run.ErrInvalidInput},
		{"URLがhttpでもhttpsでもないとき、ErrInvalidInputを返す", 0, goalFunc, "ftp://example.com/a", "page-agent/1", nil, func(t *testing.T) run.Decision { return mustRequest(t) }, run.ErrInvalidInput},
		{"未知の取得形式のとき、ErrInvalidInputを返す", 0, goalFunc, "https://example.com/a", "unknown/1", nil, func(t *testing.T) run.Decision { return mustRequest(t) }, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.RestoreStep(run.StoredStep{
				Base: tt.base, Event: tt.event(t), URL: tt.url, Title: "題", Format: tt.format, TargetTexts: tt.targetTexts, Decision: tt.decision(t),
			})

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
			decision := mustRequest(t)
			decision.Note = tt.note

			// act
			_, err := run.RestoreStep(run.StoredStep{Event: mustGoal(t, "送付先を変えたい"), URL: "https://example.com/a", Title: "題", Format: "page-agent/1", Decision: decision})

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRestoreStep_values(t *testing.T) {
	t.Run("保存した値がルールに合うとき、その値とクエリを除いたURLを返す", func(t *testing.T) {
		// arrange
		event := mustEvent(t, run.Completed)
		decision := mustRequest(t, 1, 12)

		// act
		s, err := run.RestoreStep(run.StoredStep{
			Base: 2, Event: event, URL: "https://example.com/a?mail=a@example.com", Title: "題", Format: "page-agent/1",
			TargetTexts: []string{"契約情報", "変更する"}, Decision: decision, Hidden: true,
		})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if s.Base() != 2 || s.Event() != event || s.URL() != "https://example.com/a" || s.Title() != "題" || s.Format() != "page-agent/1" || !s.Hidden() {
			t.Fatalf("step = %+v", s)
		}
		if !slices.Equal(s.TargetTexts(), []string{"契約情報", "変更する"}) || s.Decision().Action.Type() != run.Request {
			t.Fatalf("TargetTexts() = %v, Decision() = %+v", s.TargetTexts(), s.Decision())
		}
	})

	t.Run("生成した後に元の要素の文言を変更したとき、Stepの要素の文言は変わらない", func(t *testing.T) {
		// arrange
		texts := []string{"契約情報"}
		s, err := run.RestoreStep(run.StoredStep{
			Event: mustGoal(t, "送付先を変えたい"), URL: "https://example.com/a", Title: "題", Format: "page-agent/1",
			TargetTexts: texts, Decision: mustRequest(t, 1),
		})
		if err != nil {
			t.Fatal(err)
		}

		// act
		texts[0] = "別"
		s.TargetTexts()[0] = "別"

		// assert
		if got := s.TargetTexts(); got[0] != "契約情報" {
			t.Fatalf("TargetTexts() = %v", got)
		}
	})
}

// goalFunc は、テーブルで使う、goal の Event を返す。
func goalFunc(t *testing.T) run.Event { return mustGoal(t, "送付先を変えたい") }

// changedFunc は、テーブルで使う、changed の Event を返す。
func changedFunc(t *testing.T) run.Event { return mustEvent(t, run.Changed) }

// mustStep は、番号 base のステップの表示の後に出来事 event が起き、pageContent の画面で decision を判断した Step を返す。
// 要素の文言は、pageContent の要素のインデックス 1 と 12 のみに対応する。
func mustStep(t *testing.T, base int, event run.Event, decision run.Decision, hidden bool) run.Step {
	t.Helper()
	texts := map[int]string{1: "契約情報", 12: "変更する"}
	var targetTexts []string
	if op, ok := decision.Action.Operation(); ok {
		if target, ok := op.Target(); ok {
			targetTexts = append(targetTexts, texts[target])
		}
	}
	for _, target := range decision.Action.Targets() {
		targetTexts = append(targetTexts, texts[target])
	}
	s, err := run.RestoreStep(run.StoredStep{
		Base: base, Event: event, URL: "https://example.com/contract", Title: "契約情報", Format: "page-agent/1",
		TargetTexts: targetTexts, Decision: decision, Hidden: hidden,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
