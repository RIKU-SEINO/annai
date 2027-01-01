package run_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestStart(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		goal string
		want error
	}{
		{"目的があるとき、有効期限が1時間後のRunを生成する", "送付先を変えたい", nil},
		{"目的が空のとき、ErrInvalidInputを返す", " ", run.ErrInvalidInput},
		{"目的が上限の文字数のとき、Runを生成する", strings.Repeat("あ", run.MaxGoalLength), nil},
		{"目的が上限の文字数を超えるとき、ErrInvalidInputを返す", strings.Repeat("あ", run.MaxGoalLength+1), run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			r, err := run.Start("r1", tt.goal, now)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && (!r.ExpiresAt().Equal(now.Add(time.Hour)) || r.Version() != 0) {
				t.Fatalf("ExpiresAt() = %v, Version() = %d", r.ExpiresAt(), r.Version())
			}
		})
	}
}

func TestRestore(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		id      run.ID
		version int
		want    error
	}{
		{"値がルールに合うとき、Runを生成する", "r1", 3, nil},
		{"IDが空のとき、ErrInvalidInputを返す", " ", 1, run.ErrInvalidInput},
		{"バージョンが負のとき、ErrInvalidInputを返す", "r1", -1, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.Restore(tt.id, "送付先を変えたい", nil, tt.version, now)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("目的が上限の文字数を超えるとき、ErrInvalidInputを返す", func(t *testing.T) {
		// act
		_, err := run.Restore("r1", strings.Repeat("あ", run.MaxGoalLength+1), nil, 1, now)

		// assert
		if !errors.Is(err, run.ErrInvalidInput) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("渡したステップのスライスを後から変更したとき、Runのステップは変わらない", func(t *testing.T) {
		// arrange
		step, err := run.RestoreStep(run.StoredStep{URL: "https://example.com/contract", Title: "契約情報", Format: "page-agent/1", Decision: mustDecision(t, run.Request, nil, ""), Result: run.Done})
		if err != nil {
			t.Fatal(err)
		}
		steps := []run.Step{step}
		r, err := run.Restore("r1", "送付先を変えたい", steps, 1, now)
		if err != nil {
			t.Fatal(err)
		}

		// act
		steps[0] = run.Step{}

		// assert
		if r.Steps()[0].Decision().Action.Type() != run.Request {
			t.Fatal("ステップが書き換わった")
		}
	})
}

func TestRun_AddStep(t *testing.T) {
	// arrange
	onPage, notOnPage := 12, 99
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		want     error
	}{
		{"要素のインデックスが画面にあるとき、ステップを追加する", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &onPage, "") }, nil},
		{"要素のインデックスのない操作のとき、ステップを追加する", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, nil},
		{"要素のインデックスが画面にないとき、ErrTargetNotOnPageを返す", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &notOnPage, "") }, run.ErrTargetNotOnPage},
		{"操作が空のとき、ErrInvalidActionを返す", func(*testing.T) run.Decision { return run.Decision{} }, run.ErrInvalidAction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			later := now.Add(30 * time.Minute)

			// act
			err := r.AddStep(mustPage(t), tt.decision(t), later)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && !r.ExpiresAt().Equal(later.Add(time.Hour)) {
				t.Fatalf("有効期限が延長されていない: %v", r.ExpiresAt())
			}
			if err != nil && len(r.Steps()) != 0 {
				t.Fatalf("拒否したのにステップが追加されている")
			}
		})
	}
}

func TestRun_AddStep_limit(t *testing.T) {
	// arrange
	r := mustStart(t)
	for range run.MaxSteps {
		if err := r.AddStep(mustPage(t), mustDecision(t, run.Request, nil, ""), now); err != nil {
			t.Fatal(err)
		}
	}

	// act
	err := r.AddStep(mustPage(t), mustDecision(t, run.Request, nil, ""), now)

	// assert
	if !errors.Is(err, run.ErrLimitExceeded) || len(r.Steps()) != run.MaxSteps {
		t.Fatalf("err = %v, len(Steps()) = %d", err, len(r.Steps()))
	}
}

func TestRun_AddStep_keepsPageSummary(t *testing.T) {
	t.Run("クリックする操作のとき、画面の構造ではなくURLとタイトルと要素の文言を保持する", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		one := 1

		// act
		err := r.AddStep(mustPage(t), mustDecision(t, run.Click, &one, ""), now)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		s := r.Steps()[0]
		if s.URL() != "https://example.com/contract" || s.Title() != "契約情報" || s.Format() != "page-agent/1" || s.TargetText() != "契約情報" {
			t.Fatalf("step = %+v", s)
		}
	})

	t.Run("要素の文言が長いとき、上限の文字数で切り詰める", func(t *testing.T) {
		// arrange
		page, err := run.NewPage("https://example.com/", "題", "page-agent/1", "[5]<button >"+strings.Repeat("あ", 150)+" />")
		if err != nil {
			t.Fatal(err)
		}
		five := 5
		r := mustStart(t)

		// act
		err = r.AddStep(page, mustDecision(t, run.Click, &five, ""), now)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Steps()[0].TargetText(); got != strings.Repeat("あ", 100) {
			t.Fatalf("TargetText() = %q", got)
		}
	})
}

func TestRun_IsExpired(t *testing.T) {
	// arrange
	r := mustStart(t)
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"有効期限の前のとき、falseを返す", now.Add(59 * time.Minute), false},
		{"有効期限ちょうどのとき、trueを返す", now.Add(time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got := r.IsExpired(tt.at)

			// assert
			if got != tt.want {
				t.Fatalf("IsExpired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRun_NavigationInput(t *testing.T) {
	// arrange
	one, marked := 1, 12
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		result   run.StepResult
		want     run.HistoryItem
	}{
		{"結果を受信したクリックの操作のとき、要素の文言と結果を含める", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &one, "") }, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Click, TargetText: "契約情報", Result: run.Done}},
		{"結果を受信していないとき、結果を空にする", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &one, "") }, "", run.HistoryItem{Title: "契約情報", ActionType: run.Click, TargetText: "契約情報"}},
		{"入力する操作のとき、入力する内容を含める", func(t *testing.T) run.Decision { return mustDecision(t, run.Input, &one, "山田") }, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Input, TargetText: "契約情報", Value: "山田", Result: run.Done}},
		{"要素のインデックスのない操作のとき、要素の文言を空にする", func(t *testing.T) run.Decision { return mustDecision(t, run.Back, nil, "") }, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Back, Result: run.Done}},
		{"`*`の付いた要素のとき、文言を含める", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &marked, "") }, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Click, TargetText: "変更する", Result: run.Done}},
		{"提示した操作を利用者が実行しなかったとき、結果を含める", func(t *testing.T) run.Decision { return mustDecision(t, run.Click, &one, "") }, run.Skipped, run.HistoryItem{Title: "契約情報", ActionType: run.Click, TargetText: "契約情報", Result: run.Skipped}},
		{"requestのとき、依頼の内容を含める", func(t *testing.T) run.Decision { return mustDecision(t, run.Request, nil, "") }, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Request, Message: "説明", Result: run.Done}},
		{"メモがあるとき、メモを含める", func(t *testing.T) run.Decision {
			d := mustDecision(t, run.Back, nil, "")
			d.Note = "プランAは月3000円"
			return d
		}, run.Done, run.HistoryItem{Title: "契約情報", ActionType: run.Back, Result: run.Done, Note: "プランAは月3000円"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			if err := r.AddStep(mustPage(t), tt.decision(t), now); err != nil {
				t.Fatal(err)
			}
			if tt.result != "" {
				if err := r.RecordResult(tt.result, run.Answer{}); err != nil {
					t.Fatal(err)
				}
			}
			next := mustPage(t)

			// act
			got := r.NavigationInput(next)

			// assert
			if got.Goal != "送付先を変えたい" || got.Page.URL() != next.URL() || len(got.History) != 1 {
				t.Fatalf("input = %+v", got)
			}
			if got.History[0] != tt.want {
				t.Fatalf("History[0] = %+v, want %+v", got.History[0], tt.want)
			}
		})
	}

	t.Run("要素の文言が空のとき、要素のインデックスを含める", func(t *testing.T) {
		// arrange
		page, err := run.NewPage("https://example.com/", "題", "page-agent/1", "[5]<button > />")
		if err != nil {
			t.Fatal(err)
		}
		five := 5
		r := mustStart(t)
		if err := r.AddStep(page, mustDecision(t, run.Click, &five, ""), now); err != nil {
			t.Fatal(err)
		}

		// act
		got := r.NavigationInput(page)

		// assert
		if got.History[0].TargetText != "[5]" {
			t.Fatalf("TargetText = %q", got.History[0].TargetText)
		}
	})
}

func TestRun_RecordResult(t *testing.T) {
	t.Run("ステップがあるとき、最後のステップに結果を記録する", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		if err := r.AddStep(mustPage(t), mustDecision(t, run.Request, nil, ""), now); err != nil {
			t.Fatal(err)
		}

		// act
		err := r.RecordResult(run.Done, run.Answer{})

		// assert
		if err != nil || r.Steps()[0].Result() != run.Done {
			t.Fatalf("err = %v, Result() = %q", err, r.Steps()[0].Result())
		}
	})

	t.Run("ステップがないとき、クライアントの誤りではないErrNoStepを返す", func(t *testing.T) {
		// arrange
		r := mustStart(t)

		// act
		err := r.RecordResult(run.Done, run.Answer{})

		// assert
		if !errors.Is(err, run.ErrNoStep) || errors.Is(err, run.ErrInvalidInput) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("未知の結果のとき、記録せずにErrInvalidInputを返す", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		if err := r.AddStep(mustPage(t), mustDecision(t, run.Request, nil, ""), now); err != nil {
			t.Fatal(err)
		}

		// act
		err := r.RecordResult(run.StepResult("unknown"), run.Answer{})

		// assert
		if !errors.Is(err, run.ErrInvalidInput) || r.Steps()[0].Result() != "" {
			t.Fatalf("err = %v, Result() = %q", err, r.Steps()[0].Result())
		}
	})
}

func TestRun_RecordResult_answer(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		answer   func(t *testing.T) run.Answer
		want     error
	}{
		{"askに選択肢の番号で回答したとき、記録する", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(t *testing.T) run.Answer { return mustOptionAnswer(t, 1) }, nil},
		{"askに自由記述で回答したとき、記録する", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(t *testing.T) run.Answer { return mustTextAnswer(t, "両方") }, nil},
		{"askに回答がないとき、記録する", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(*testing.T) run.Answer { return run.Answer{} }, nil},
		{"選択肢にない番号で回答したとき、ErrInvalidInputを返す", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(t *testing.T) run.Answer { return mustOptionAnswer(t, 2) }, run.ErrInvalidInput},
		{"ask以外に回答したとき、ErrInvalidInputを返す", func(t *testing.T) run.Decision { return mustDecision(t, run.Back, nil, "") }, func(t *testing.T) run.Answer { return mustTextAnswer(t, "両方") }, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			if err := r.AddStep(mustPage(t), tt.decision(t), now); err != nil {
				t.Fatal(err)
			}
			answer := tt.answer(t)

			// act
			err := r.RecordResult(run.Done, answer)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && r.Steps()[0].Answer() != answer {
				t.Fatalf("Answer() = %+v", r.Steps()[0].Answer())
			}
		})
	}
}

func TestRun_IsEnded(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		typ  run.ActionType
		want bool
	}{
		{"最後の操作がrequestのとき、終了していないと判定する", run.Request, false},
		{"最後の操作がbackのとき、終了していないと判定する", run.Back, false},
		{"最後の操作がfinishのとき、終了したと判定する", run.Finish, true},
		{"最後の操作がunableのとき、終了したと判定する", run.Unable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			if err := r.AddStep(mustPage(t), mustDecision(t, tt.typ, nil, ""), now); err != nil {
				t.Fatal(err)
			}

			// act
			got := r.IsEnded()

			// assert
			if got != tt.want {
				t.Fatalf("IsEnded() = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("ステップがないとき、終了していないと判定する", func(t *testing.T) {
		// act
		got := mustStart(t).IsEnded()

		// assert
		if got {
			t.Fatal("IsEnded() = true")
		}
	})
}

func TestRun_ended(t *testing.T) {
	// arrange
	ended := func(t *testing.T) *run.Run {
		t.Helper()
		r := mustStart(t)
		if err := r.AddStep(mustPage(t), mustDecision(t, run.Finish, nil, ""), now); err != nil {
			t.Fatal(err)
		}
		return r
	}

	t.Run("終了したRunに結果を記録しようとしたとき、ErrRunEndedを返す", func(t *testing.T) {
		// arrange
		r := ended(t)

		// act
		err := r.RecordResult(run.Done, run.Answer{})

		// assert
		if !errors.Is(err, run.ErrRunEnded) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("終了したRunにステップを追加しようとしたとき、ErrRunEndedを返す", func(t *testing.T) {
		// arrange
		r := ended(t)

		// act
		err := r.AddStep(mustPage(t), mustDecision(t, run.Request, nil, ""), now)

		// assert
		if !errors.Is(err, run.ErrRunEnded) || len(r.Steps()) != 1 {
			t.Fatalf("err = %v, steps = %d", err, len(r.Steps()))
		}
	})
}

func TestRun_NavigationInput_answer(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		answer func(t *testing.T) run.Answer
		want   string
	}{
		{"選択肢で回答したとき、選択肢の文言を含める", func(t *testing.T) run.Answer { return mustOptionAnswer(t, 1) }, "請求書の送付先"},
		{"自由記述で回答したとき、その文を含める", func(t *testing.T) run.Answer { return mustTextAnswer(t, "両方") }, "両方"},
		{"回答がないとき、空にする", func(*testing.T) run.Answer { return run.Answer{} }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			if err := r.AddStep(mustPage(t), mustAsk(t, "契約者の住所", "請求書の送付先"), now); err != nil {
				t.Fatal(err)
			}
			if err := r.RecordResult(run.Done, tt.answer(t)); err != nil {
				t.Fatal(err)
			}

			// act
			got := r.NavigationInput(mustPage(t)).History[0]

			// assert
			if got.Message != "どちらの住所ですか" || got.Answer != tt.want {
				t.Fatalf("History[0] = %+v", got)
			}
		})
	}
}

// now は、テストで使う時刻を表す。
var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// mustStart は、目的を保持する新しい Run を返す。
func mustStart(t *testing.T) *run.Run {
	t.Helper()
	r, err := run.Start("r1", "送付先を変えたい", now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
