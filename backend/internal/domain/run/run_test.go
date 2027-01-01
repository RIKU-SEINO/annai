package run_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestStart(t *testing.T) {
	t.Run("IDがあるとき、ステップのない、有効期限が1時間後のRunを生成する", func(t *testing.T) {
		// act
		r, err := run.Start("r1", now)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if r.ID() != "r1" || len(r.Steps()) != 0 || r.Version() != 0 || !r.ExpiresAt().Equal(now.Add(time.Hour)) {
			t.Fatalf("ID() = %q, len(Steps()) = %d, Version() = %d, ExpiresAt() = %v", r.ID(), len(r.Steps()), r.Version(), r.ExpiresAt())
		}
	})

	t.Run("IDが空白のみのとき、ErrInvalidInputを返す", func(t *testing.T) {
		// act
		_, err := run.Start(" ", now)

		// assert
		if !errors.Is(err, run.ErrInvalidInput) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestRestore(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		id      run.ID
		version int
		steps   func(t *testing.T) []run.Step
		want    error
	}{
		{"ステップがなく値がルールに合うとき、Runを生成する", "r1", 3, func(*testing.T) []run.Step { return nil }, nil},
		{"IDが空白のみのとき、ErrInvalidInputを返す", " ", 1, func(*testing.T) []run.Step { return nil }, run.ErrInvalidInput},
		{"バージョンが負のとき、ErrInvalidInputを返す", "r1", -1, func(*testing.T) []run.Step { return nil }, run.ErrInvalidInput},
		{"ステップが上限の数のとき、Runを生成する", "r1", 1, func(t *testing.T) []run.Step { return backSteps(t, run.MaxSteps) }, nil},
		{"ステップが上限の数を超えるとき、ErrInvalidInputを返す", "r1", 1, func(t *testing.T) []run.Step { return backSteps(t, run.MaxSteps+1) }, run.ErrInvalidInput},
		{"ステップが自身より前の番号を最後に表示していたステップとして持つとき、Runを生成する", "r1", 1, func(t *testing.T) []run.Step {
			return []run.Step{
				mustStep(t, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""), false),
				mustStep(t, 1, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""), true),
				mustStep(t, 1, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""), false),
			}
		}, nil},
		{"ステップが自身の番号を最後に表示していたステップとして持つとき、ErrInvalidInputを返す", "r1", 1, func(t *testing.T) []run.Step {
			return []run.Step{
				mustStep(t, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""), false),
				mustStep(t, 2, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""), false),
			}
		}, run.ErrInvalidInput},
		{"最初のステップの出来事がgoalでないとき、ErrInvalidInputを返す", "r1", 1, func(t *testing.T) []run.Step {
			return []run.Step{mustStep(t, 0, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""), false)}
		}, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.Restore(tt.id, tt.steps(t), tt.version, now)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("渡したステップのスライスを後から変更したとき、Runのステップは変わらない", func(t *testing.T) {
		// arrange
		steps := backSteps(t, 1)
		r, err := run.Restore("r1", steps, 1, now)
		if err != nil {
			t.Fatal(err)
		}

		// act
		steps[0] = run.Step{}

		// assert
		if r.Steps()[0].Decision().Action.Type() != run.Operate {
			t.Fatal("ステップが書き換わった")
		}
	})
}

func TestRun_NewTurn_first(t *testing.T) {
	// arrange
	tests := []struct {
		name  string
		base  int
		event func(t *testing.T) run.Event
		want  error
	}{
		{"番号が0で出来事がgoalのとき、Turnを生成する", 0, goalFunc, nil},
		{"番号が0で出来事がgoalでないとき、ErrInvalidInputを返す", 0, changedFunc, run.ErrInvalidInput},
		{"番号が1で出来事がgoalのとき、ErrInvalidInputを返す", 1, goalFunc, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run("ステップがなく"+tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)

			// act
			turn, err := r.NewTurn(tt.base, tt.event(t))

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && turn.Base() != 0 {
				t.Fatalf("Base() = %d", turn.Base())
			}
		})
	}
}

func TestRun_NewTurn_base(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		base int
		want error
	}{
		{"最後のステップの番号のとき、Turnを生成する", 3, nil},
		{"最後のステップを判断したときに表示されていたステップの番号のとき、Turnを生成する", 2, nil},
		{"それより前のステップの番号のとき、ErrInvalidInputを返す", 1, run.ErrInvalidInput},
		{"0のとき、ErrInvalidInputを返す", 0, run.ErrInvalidInput},
		{"負のとき、ErrInvalidInputを返す", -1, run.ErrInvalidInput},
		{"ステップの数より大きいとき、ErrInvalidInputを返す", 4, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run("3つのステップが順に表示され、番号が"+tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))
			mustAdd(t, r, 1, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))
			mustAdd(t, r, 2, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))

			// act
			turn, err := r.NewTurn(tt.base, mustEvent(t, run.Changed))

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && turn.Base() != tt.base {
				t.Fatalf("Base() = %d, want %d", turn.Base(), tt.base)
			}
		})
	}

	hiddenTests := []struct {
		name string
		base int
		want error
	}{
		{"表示されなかったステップの番号のとき、ErrInvalidInputを返す", 3, run.ErrInvalidInput},
		{"後から追加した最後のステップの番号のとき、Turnを生成する", 4, nil},
		{"後から追加した最後のステップを判断したときに表示されていたステップの番号のとき、Turnを生成する", 2, nil},
	}
	for _, tt := range hiddenTests {
		t.Run("3番目のステップが表示されず、番号が"+tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))
			mustAdd(t, r, 1, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))
			mustAdd(t, r, 2, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))
			mustAdd(t, r, 2, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""))

			// act
			_, err := r.NewTurn(tt.base, mustEvent(t, run.Changed))

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	lastHiddenTests := []struct {
		name string
		base int
		want error
	}{
		{"表示されなかった最後のステップの番号のとき、ErrInvalidInputを返す", 3, run.ErrInvalidInput},
		{"表示したステップのうち最後のステップの番号のとき、Turnを生成する", 2, nil},
		{"表示したステップのうち最後のステップを判断したときに表示されていたステップの番号のとき、Turnを生成する", 1, nil},
	}
	for _, tt := range lastHiddenTests {
		t.Run("保存した最後のステップが表示されず、番号が"+tt.name, func(t *testing.T) {
			// arrange
			steps := backSteps(t, 3)
			stored := mustStep(t, steps[2].Base(), steps[2].Event(), steps[2].Decision(), true)
			r := mustRestore(t, steps[0], steps[1], stored)

			// act
			_, err := r.NewTurn(tt.base, mustEvent(t, run.Changed))

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("ステップが1つのとき、番号に0を指定するとErrInvalidInputを返す", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))

		// act
		_, err := r.NewTurn(0, mustGoal(t, "請求書の宛名も変えたい"))

		// assert
		if !errors.Is(err, run.ErrInvalidInput) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestRun_NewTurn_event(t *testing.T) {
	// arrange
	events := map[run.EventType]func(t *testing.T) run.Event{
		run.Operated:  func(t *testing.T) run.Event { return mustOperated(t, true) },
		run.Cancelled: func(t *testing.T) run.Event { return mustEvent(t, run.Cancelled) },
		run.Changed:   changedFunc,
		run.Completed: func(t *testing.T) run.Event { return mustEvent(t, run.Completed) },
		run.Skipped:   func(t *testing.T) run.Event { return mustEvent(t, run.Skipped) },
		run.Answered:  func(t *testing.T) run.Event { return mustAnswered(t, mustOptionAnswer(t, 0)) },
		run.GoalEvent: goalFunc,
	}
	tests := []struct {
		action   run.ActionType
		decision func(t *testing.T) run.Decision
		allowed  []run.EventType
	}{
		{run.Operate, func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, []run.EventType{run.Operated, run.Cancelled, run.Changed, run.GoalEvent}},
		{run.Request, func(t *testing.T) run.Decision { return mustRequest(t) }, []run.EventType{run.Changed, run.Completed, run.Skipped, run.GoalEvent}},
		{run.Ask, func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, []run.EventType{run.Answered, run.Skipped, run.Changed, run.GoalEvent}},
		{run.Finish, func(t *testing.T) run.Decision { return mustFinish(t, run.Achieved, "") }, []run.EventType{run.GoalEvent}},
	}
	for _, tt := range tests {
		for _, typ := range []run.EventType{run.Operated, run.Cancelled, run.Changed, run.Completed, run.Skipped, run.Answered, run.GoalEvent} {
			var want error
			result := "Turnを生成する"
			if !slices.Contains(tt.allowed, typ) {
				want, result = run.ErrInvalidInput, "ErrInvalidInputを返す"
			}
			t.Run("最後に表示した操作が"+string(tt.action)+"で出来事が"+string(typ)+"のとき、"+result, func(t *testing.T) {
				// arrange
				r := mustStart(t)
				mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), tt.decision(t))

				// act
				_, err := r.NewTurn(1, events[typ](t))

				// assert
				if !errors.Is(err, want) {
					t.Fatalf("err = %v, want %v", err, want)
				}
			})
		}
	}
}

func TestRun_NewTurn_answer(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		answer func(t *testing.T) run.Answer
		want   error
	}{
		{"選択肢にある番号で回答したとき、Turnを生成する", func(t *testing.T) run.Answer { return mustOptionAnswer(t, 1) }, nil},
		{"選択肢にない番号で回答したとき、ErrInvalidInputを返す", func(t *testing.T) run.Answer { return mustOptionAnswer(t, 2) }, run.ErrInvalidInput},
		{"自由記述で回答したとき、Turnを生成する", func(t *testing.T) run.Answer { return mustTextAnswer(t, "両方") }, nil},
	}
	for _, tt := range tests {
		t.Run("2つの選択肢のaskに"+tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustAsk(t, "契約者の住所", "請求書の送付先"))

			// act
			_, err := r.NewTurn(1, mustAnswered(t, tt.answer(t)))

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRun_AddStep(t *testing.T) {
	// arrange
	onPage, notOnPage := 12, 99
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		want     error
	}{
		{"操作する要素が画面にあるとき、ステップを追加する", func(t *testing.T) run.Decision { return mustOperate(t, run.Click, &onPage, "") }, nil},
		{"枠で囲む要素がすべて画面にあるとき、ステップを追加する", func(t *testing.T) run.Decision { return mustRequest(t, 1, 12) }, nil},
		{"要素のインデックスのない操作のとき、ステップを追加する", func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, nil},
		{"操作する要素が画面にないとき、ErrTargetNotOnPageを返す", func(t *testing.T) run.Decision { return mustOperate(t, run.Click, &notOnPage, "") }, run.ErrTargetNotOnPage},
		{"枠で囲む要素の1つが画面にないとき、ErrTargetNotOnPageを返す", func(t *testing.T) run.Decision { return mustRequest(t, 1, notOnPage) }, run.ErrTargetNotOnPage},
		{"操作が空のとき、ErrInvalidActionを返す", func(*testing.T) run.Decision { return run.Decision{} }, run.ErrInvalidAction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			turn := mustTurn(t, r, 0, mustGoal(t, "送付先を変えたい"))
			later := now.Add(30 * time.Minute)

			// act
			n, err := r.AddStep(turn, mustPage(t), tt.decision(t), later)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err == nil && (n != 1 || len(r.Steps()) != 1 || !r.ExpiresAt().Equal(later.Add(time.Hour))) {
				t.Fatalf("n = %d, len(Steps()) = %d, ExpiresAt() = %v", n, len(r.Steps()), r.ExpiresAt())
			}
			if err != nil && (len(r.Steps()) != 0 || !r.ExpiresAt().Equal(now.Add(time.Hour))) {
				t.Fatalf("拒否したのに Run が変わった: len(Steps()) = %d, ExpiresAt() = %v", len(r.Steps()), r.ExpiresAt())
			}
		})
	}
}

func TestRun_AddStep_base(t *testing.T) {
	t.Run("turnの番号が最後のステップより前のとき、その番号より後のステップを表示されなかったステップにする", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))
		mustAdd(t, r, 1, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))

		// act
		n := mustAdd(t, r, 1, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""))

		// assert
		steps := r.Steps()
		if n != 3 || steps[0].Hidden() || !steps[1].Hidden() || steps[2].Hidden() {
			t.Fatalf("n = %d, Hidden() = %v, %v, %v", n, steps[0].Hidden(), steps[1].Hidden(), steps[2].Hidden())
		}
		if steps[2].Base() != 1 || steps[2].Event().Type() != run.Changed {
			t.Fatalf("Base() = %d, Event() = %+v", steps[2].Base(), steps[2].Event())
		}
	})

	t.Run("turnの番号が最後のステップのとき、どのステップも表示されなかったステップにしない", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))

		// act
		mustAdd(t, r, 1, mustOperated(t, true), mustOperate(t, run.Back, nil, ""))

		// assert
		for i, s := range r.Steps() {
			if s.Hidden() {
				t.Fatalf("Steps()[%d].Hidden() = true", i)
			}
		}
	})
}

func TestRun_AddStep_previousDone(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		want     bool
	}{
		{"turnの番号のステップの操作がrequestのとき、依頼が済んだかを保存する", func(t *testing.T) run.Decision { return mustRequest(t) }, true},
		{"turnの番号のステップの操作がoperateのとき、依頼が済んだかを保存しない", func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, false},
		{"turnの番号のステップの操作がaskのとき、依頼が済んだかを保存しない", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), tt.decision(t))
			decision := mustOperate(t, run.Back, nil, "")
			decision.PreviousDone = new(true)

			// act
			mustAdd(t, r, 1, mustEvent(t, run.Changed), decision)

			// assert
			got := r.Steps()[1].Decision().PreviousDone
			if (got != nil) != tt.want || (got != nil && !*got) {
				t.Fatalf("PreviousDone = %v, want saved = %v", got, tt.want)
			}
		})
	}

	t.Run("最初のturnのとき、依頼が済んだかを保存しない", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		decision := mustOperate(t, run.Back, nil, "")
		decision.PreviousDone = new(true)

		// act
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), decision)

		// assert
		if got := r.Steps()[0].Decision().PreviousDone; got != nil {
			t.Fatalf("PreviousDone = %v", *got)
		}
	})
}

func TestRun_AddStep_keepsPageSummary(t *testing.T) {
	t.Run("クリックする操作のとき、画面の構造ではなくURLとタイトルと要素の文言を保持する", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		one := 1

		// act
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Click, &one, ""))

		// assert
		s := r.Steps()[0]
		if s.URL() != "https://example.com/contract" || s.Title() != "契約情報" || s.Format() != "page-agent/1" || !slices.Equal(s.TargetTexts(), []string{"契約情報"}) {
			t.Fatalf("step = %+v", s)
		}
	})

	t.Run("requestで枠で囲む要素が複数あるとき、要素の文言を枠で囲む要素の順に保持する", func(t *testing.T) {
		// arrange
		r := mustStart(t)

		// act
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustRequest(t, 12, 1))

		// assert
		if got := r.Steps()[0].TargetTexts(); !slices.Equal(got, []string{"変更する", "契約情報"}) {
			t.Fatalf("TargetTexts() = %v", got)
		}
	})

	t.Run("要素の文言が長いとき、100文字で切り詰める", func(t *testing.T) {
		// arrange
		page, err := run.NewPage("https://example.com/", "題", "page-agent/1", "[5]<button >"+strings.Repeat("あ", 150)+" />")
		if err != nil {
			t.Fatal(err)
		}
		five := 5
		r := mustStart(t)
		turn := mustTurn(t, r, 0, mustGoal(t, "送付先を変えたい"))

		// act
		_, err = r.AddStep(turn, page, mustOperate(t, run.Click, &five, ""), now)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Steps()[0].TargetTexts(); !slices.Equal(got, []string{strings.Repeat("あ", 100)}) {
			t.Fatalf("TargetTexts() = %q", got)
		}
	})

	t.Run("要素の文言が空のとき、要素のインデックスを保持する", func(t *testing.T) {
		// arrange
		page, err := run.NewPage("https://example.com/", "題", "page-agent/1", "[5]<button > />")
		if err != nil {
			t.Fatal(err)
		}
		five := 5
		r := mustStart(t)
		turn := mustTurn(t, r, 0, mustGoal(t, "送付先を変えたい"))

		// act
		_, err = r.AddStep(turn, page, mustOperate(t, run.Click, &five, ""), now)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Steps()[0].TargetTexts(); !slices.Equal(got, []string{"[5]"}) {
			t.Fatalf("TargetTexts() = %q", got)
		}
	})
}

func TestRun_CheckStepLimit(t *testing.T) {
	// arrange
	tests := []struct {
		name   string
		steps  int
		goalAt []int
		event  func(t *testing.T) run.Event
		want   error
	}{
		{"Runのステップが上限の数より1つ少ないとき、nilを返す", run.MaxSteps - 1, nil, goalFunc, nil},
		{"Runのステップが上限の数のとき、出来事がgoalでもErrLimitExceededを返す", run.MaxSteps, nil, goalFunc, run.ErrLimitExceeded},
		{"目的のステップが上限の数より1つ少ないとき、nilを返す", run.MaxGoalSteps - 1, nil, changedFunc, nil},
		{"目的のステップが上限の数のとき、ErrLimitExceededを返す", run.MaxGoalSteps, nil, changedFunc, run.ErrLimitExceeded},
		{"目的のステップが上限の数で出来事がgoalのとき、nilを返す", run.MaxGoalSteps, nil, goalFunc, nil},
		{"最後にgoalを受け取ったステップから数えて上限の数より1つ少ないとき、nilを返す", 40, []int{40 - run.MaxGoalSteps + 2}, changedFunc, nil},
		{"最後にgoalを受け取ったステップから数えて上限の数のとき、ErrLimitExceededを返す", 40, []int{40 - run.MaxGoalSteps + 1}, changedFunc, run.ErrLimitExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustRestore(t, backSteps(t, tt.steps, tt.goalAt...)...)
			turn := mustTurn(t, r, tt.steps, tt.event(t))

			// act
			err := r.CheckStepLimit(turn)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("表示されなかったステップを含めて目的のステップが上限の数のとき、ErrLimitExceededを返す", func(t *testing.T) {
		// arrange
		steps := backSteps(t, run.MaxGoalSteps-1)
		last := len(steps)
		steps[last-1] = mustStep(t, steps[last-1].Base(), steps[last-1].Event(), steps[last-1].Decision(), true)
		steps = append(steps, mustStep(t, last-1, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""), false))
		r := mustRestore(t, steps...)
		turn := mustTurn(t, r, len(steps), mustEvent(t, run.Changed))

		// act
		err := r.CheckStepLimit(turn)

		// assert
		if !errors.Is(err, run.ErrLimitExceeded) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestRun_AddStep_limit(t *testing.T) {
	t.Run("目的のステップが上限の数のとき、追加せず、どのステップも表示されなかったステップにせずにErrLimitExceededを返す", func(t *testing.T) {
		// arrange
		r := mustRestore(t, backSteps(t, run.MaxGoalSteps)...)
		turn := mustTurn(t, r, run.MaxGoalSteps-1, mustEvent(t, run.Changed))

		// act
		_, err := r.AddStep(turn, mustPage(t), mustOperate(t, run.Back, nil, ""), now)

		// assert
		steps := r.Steps()
		if !errors.Is(err, run.ErrLimitExceeded) || len(steps) != run.MaxGoalSteps || steps[len(steps)-1].Hidden() {
			t.Fatalf("err = %v, len(Steps()) = %d, Hidden() = %v", err, len(steps), steps[len(steps)-1].Hidden())
		}
	})

	t.Run("Runのステップが上限の数のとき、出来事がgoalでも追加せずにErrLimitExceededを返す", func(t *testing.T) {
		// arrange
		r := mustRestore(t, backSteps(t, run.MaxSteps)...)
		turn := mustTurn(t, r, run.MaxSteps, mustGoal(t, "請求書の宛名も変えたい"))

		// act
		_, err := r.AddStep(turn, mustPage(t), mustOperate(t, run.Back, nil, ""), now)

		// assert
		if !errors.Is(err, run.ErrLimitExceeded) || len(r.Steps()) != run.MaxSteps {
			t.Fatalf("err = %v, len(Steps()) = %d", err, len(r.Steps()))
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
	t.Run("最初のturnのとき、目的と出来事と画面を含め、前の操作の種類と履歴を空にする", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		turn := mustTurn(t, r, 0, mustGoal(t, "送付先を変えたい"))
		page := mustPage(t)

		// act
		got := r.NavigationInput(turn, page)

		// assert
		if got.Goal != "送付先を変えたい" || got.Event != (run.HistoryEvent{Type: run.GoalEvent, Goal: "送付先を変えたい"}) || got.PreviousAction != "" || got.Page.URL() != page.URL() || len(got.History) != 0 {
			t.Fatalf("input = %+v", got)
		}
	})

	t.Run("出来事がgoalでないとき、最後に受け取った目的を含める", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustFinish(t, run.Achieved, ""))
		mustAdd(t, r, 1, mustGoal(t, "請求書の宛名も変えたい"), mustAsk(t, "契約者の住所", "請求書の送付先"))
		turn := mustTurn(t, r, 2, mustEvent(t, run.Skipped))

		// act
		got := r.NavigationInput(turn, mustPage(t))

		// assert
		if got.Goal != "請求書の宛名も変えたい" || got.PreviousAction != run.Ask || got.Event != (run.HistoryEvent{Type: run.Skipped}) {
			t.Fatalf("input = %+v", got)
		}
	})
}

func TestRun_NavigationInput_history(t *testing.T) {
	// arrange
	one := 1
	goal := run.HistoryEvent{Type: run.GoalEvent, Goal: "送付先を変えたい"}
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		want     run.HistoryItem
	}{
		{"クリックするoperateのとき、操作の種類と要素の文言を含め、説明を含めない", func(t *testing.T) run.Decision { return mustOperate(t, run.Click, &one, "") }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Operate, OperationKind: run.Click, TargetTexts: []string{"契約情報"}}},
		{"入力するoperateのとき、入力する内容を含める", func(t *testing.T) run.Decision { return mustOperate(t, run.Input, &one, "山田") }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Operate, OperationKind: run.Input, TargetTexts: []string{"契約情報"}, Value: "山田"}},
		{"戻るoperateのとき、要素の文言を空にする", func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Operate, OperationKind: run.Back}},
		{"確認してから実行するoperateのとき、確認したことを含める", func(t *testing.T) run.Decision {
			a, err := run.NewAction(run.ActionSpec{
				Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &one}, Confirm: true, Label: "「変更する」を押す", Message: "説明",
			})
			if err != nil {
				t.Fatal(err)
			}
			return run.Decision{Action: a}
		}, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Operate, OperationKind: run.Click, Confirm: true, TargetTexts: []string{"契約情報"}}},
		{"requestのとき、依頼の内容と枠で囲む要素の文言を含める", func(t *testing.T) run.Decision { return mustRequest(t, 1, 12) }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Request, TargetTexts: []string{"契約情報", "変更する"}, Message: "新しい住所を入れてください"}},
		{"askのとき、質問を含める", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Ask, Message: "どちらの住所ですか"}},
		{"finishのとき、結果と原因を含める", func(t *testing.T) run.Decision { return mustFinish(t, run.Unachievable, run.ReasonNotFound) }, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Finish, Message: "説明", Outcome: run.Unachievable, Reason: run.ReasonNotFound}},
		{"メモがあるとき、メモを含める", func(t *testing.T) run.Decision {
			d := mustOperate(t, run.Back, nil, "")
			d.Note = "プランAは月3000円"
			return d
		}, run.HistoryItem{Event: goal, Title: "契約情報", ActionType: run.Operate, OperationKind: run.Back, Note: "プランAは月3000円"}},
	}
	for _, tt := range tests {
		t.Run("表示した"+tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), tt.decision(t))
			turn := mustTurn(t, r, 1, mustGoal(t, "請求書の宛名も変えたい"))

			// act
			got := r.NavigationInput(turn, mustPage(t))

			// assert
			if len(got.History) != 1 || !reflect.DeepEqual(got.History[0], tt.want) {
				t.Fatalf("History = %+v, want [%+v]", got.History, tt.want)
			}
			if got.Goal != "請求書の宛名も変えたい" || got.PreviousAction != tt.want.ActionType {
				t.Fatalf("Goal = %q, PreviousAction = %q", got.Goal, got.PreviousAction)
			}
		})
	}

	t.Run("表示されなかったステップのとき、出来事のみを含める", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustOperate(t, run.Back, nil, ""))
		mustAdd(t, r, 1, mustOperated(t, true), mustRequest(t, 1))
		mustAdd(t, r, 1, mustEvent(t, run.Changed), mustOperate(t, run.Back, nil, ""))
		turn := mustTurn(t, r, 3, mustEvent(t, run.Changed))

		// act
		got := r.NavigationInput(turn, mustPage(t)).History

		// assert
		want := run.HistoryItem{Event: run.HistoryEvent{Type: run.Operated, Succeeded: true}, Hidden: true}
		if len(got) != 3 || got[0].Hidden || !reflect.DeepEqual(got[1], want) || got[2].Hidden || got[2].ActionType != run.Operate {
			t.Fatalf("History = %+v", got)
		}
	})

	t.Run("turnの番号より後のステップのとき、追加する前でも出来事のみを含め、回答を選択肢の文言に変換する", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustAsk(t, "契約者の住所", "請求書の送付先"))
		mustAdd(t, r, 1, mustAnswered(t, mustOptionAnswer(t, 1)), mustRequest(t, 1))
		turn := mustTurn(t, r, 1, mustEvent(t, run.Changed))

		// act
		got := r.NavigationInput(turn, mustPage(t))

		// assert
		want := run.HistoryItem{Event: run.HistoryEvent{Type: run.Answered, Answer: "請求書の送付先"}, Hidden: true}
		if len(got.History) != 2 || got.History[0].Hidden || !reflect.DeepEqual(got.History[1], want) {
			t.Fatalf("History = %+v", got.History)
		}
		if got.PreviousAction != run.Ask || r.Steps()[1].Hidden() {
			t.Fatalf("PreviousAction = %q, Steps()[1].Hidden() = %v", got.PreviousAction, r.Steps()[1].Hidden())
		}
	})
}

func TestRun_NavigationInput_event(t *testing.T) {
	// arrange
	tests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		event    func(t *testing.T) run.Event
		want     run.HistoryEvent
	}{
		{"operatedで成功したとき、成功したことを含める", func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, func(t *testing.T) run.Event { return mustOperated(t, true) }, run.HistoryEvent{Type: run.Operated, Succeeded: true}},
		{"operatedで失敗したとき、失敗したことを含める", func(t *testing.T) run.Decision { return mustOperate(t, run.Back, nil, "") }, func(t *testing.T) run.Event { return mustOperated(t, false) }, run.HistoryEvent{Type: run.Operated}},
		{"answeredで選択肢の番号で回答したとき、選択肢の文言を含める", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(t *testing.T) run.Event { return mustAnswered(t, mustOptionAnswer(t, 1)) }, run.HistoryEvent{Type: run.Answered, Answer: "請求書の送付先"}},
		{"answeredで自由記述で回答したとき、その文を含める", func(t *testing.T) run.Decision { return mustAsk(t, "契約者の住所", "請求書の送付先") }, func(t *testing.T) run.Event { return mustAnswered(t, mustTextAnswer(t, "両方")) }, run.HistoryEvent{Type: run.Answered, Answer: "両方"}},
		{"completedのとき、種類のみを含める", func(t *testing.T) run.Decision { return mustRequest(t) }, func(t *testing.T) run.Event { return mustEvent(t, run.Completed) }, run.HistoryEvent{Type: run.Completed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r := mustStart(t)
			mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), tt.decision(t))
			turn := mustTurn(t, r, 1, tt.event(t))

			// act
			got := r.NavigationInput(turn, mustPage(t))

			// assert
			if got.Event != tt.want {
				t.Fatalf("Event = %+v, want %+v", got.Event, tt.want)
			}
		})
	}

	t.Run("answeredで作ったステップのとき、履歴の出来事に選択肢の文言を含める", func(t *testing.T) {
		// arrange
		r := mustStart(t)
		mustAdd(t, r, 0, mustGoal(t, "送付先を変えたい"), mustAsk(t, "契約者の住所", "請求書の送付先"))
		mustAdd(t, r, 1, mustAnswered(t, mustOptionAnswer(t, 0)), mustRequest(t))
		turn := mustTurn(t, r, 2, mustEvent(t, run.Completed))

		// act
		got := r.NavigationInput(turn, mustPage(t)).History[1].Event

		// assert
		if got != (run.HistoryEvent{Type: run.Answered, Answer: "契約者の住所"}) {
			t.Fatalf("Event = %+v", got)
		}
	})
}

// now は、テストで使う時刻を表す。
var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// mustStart は、ステップのない新しい Run を返す。
func mustStart(t *testing.T) *run.Run {
	t.Helper()
	r, err := run.Start("r1", now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// mustRestore は、ステップ steps を持つ Run を返す。
func mustRestore(t *testing.T, steps ...run.Step) *run.Run {
	t.Helper()
	r, err := run.Restore("r1", steps, 1, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// mustTurn は、r で番号 base と出来事 event を検証した Turn を返す。
func mustTurn(t *testing.T, r *run.Run, base int, event run.Event) run.Turn {
	t.Helper()
	turn, err := r.NewTurn(base, event)
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

// mustAdd は、r に、番号 base と出来事 event の Turn と pageContent の画面で判断した decision を追加し、追加したステップの番号を返す。
func mustAdd(t *testing.T, r *run.Run, base int, event run.Event, decision run.Decision) int {
	t.Helper()
	n, err := r.AddStep(mustTurn(t, r, base, event), mustPage(t), decision, now)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// backSteps は、順に表示した n 個の、戻る operate のステップを返す。
// 最初のステップと、番号が goalAt のステップは goal を、それ以外のステップは changed を受け取る。
func backSteps(t *testing.T, n int, goalAt ...int) []run.Step {
	t.Helper()
	steps := make([]run.Step, 0, n)
	for i := 1; i <= n; i++ {
		event := mustEvent(t, run.Changed)
		if i == 1 || slices.Contains(goalAt, i) {
			event = mustGoal(t, "送付先を変えたい")
		}
		steps = append(steps, mustStep(t, i-1, event, mustOperate(t, run.Back, nil, ""), false))
	}
	return steps
}

func TestRun_AddStep_staleTurn(t *testing.T) {
	// arrange
	r := mustStart(t)
	turn := mustTurn(t, r, 0, mustGoal(t, "送付先を変えたい"))
	target := 12
	if _, err := r.AddStep(turn, mustPage(t), mustOperate(t, run.Click, &target, ""), now); err != nil {
		t.Fatal(err)
	}

	// act
	_, err := r.AddStep(turn, mustPage(t), mustOperate(t, run.Click, &target, ""), now)

	// assert
	if !errors.Is(err, run.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if len(r.Steps()) != 1 {
		t.Fatalf("len(Steps()) = %d, want 1", len(r.Steps()))
	}
}
