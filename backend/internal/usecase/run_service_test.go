package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/usecase"
)

var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// fakeClock は、決まった時刻を返す usecase.Clock を表す。
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// fakeIDs は、決まった ID を返す run.IDGenerator を表す。
type fakeIDs struct{}

func (fakeIDs) NewID() run.ID { return "run-1" }

// fakeNavigator は、決まった Decision を返し、受け取った入力を保持する run.Navigator を表す。
type fakeNavigator struct {
	decision run.Decision
	err      error
	inputs   []run.NavigationInput
}

func (f *fakeNavigator) Decide(_ context.Context, input run.NavigationInput) (run.Decision, error) {
	f.inputs = append(f.inputs, input)
	return f.decision, f.err
}

// fakeRepository は、本番の実装と同じくバージョンで競合を検出し、保存と取得でコピーを渡す run.Repository を表す。
type fakeRepository struct {
	runs    map[run.ID]*run.Run
	saveErr error
	saves   int
}

func newFakeRepository() *fakeRepository { return &fakeRepository{runs: map[run.ID]*run.Run{}} }

func (f *fakeRepository) Get(_ context.Context, id run.ID) (*run.Run, error) {
	r, ok := f.runs[id]
	if !ok {
		return nil, run.ErrNotFound
	}
	return copyRun(r, r.Version())
}

func (f *fakeRepository) Save(_ context.Context, r *run.Run) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	stored, ok := f.runs[r.ID()]
	if (r.Version() == 0 && ok) || (r.Version() != 0 && (!ok || stored.Version() != r.Version())) {
		return run.ErrConflict
	}
	saved, err := copyRun(r, r.Version()+1)
	if err != nil {
		return err
	}
	f.runs[r.ID()] = saved
	f.saves++
	return nil
}

// copyRun は、r のコピーをバージョン version で返す。
func copyRun(r *run.Run, version int) (*run.Run, error) {
	return run.Restore(r.ID(), r.Steps(), version, r.ExpiresAt())
}

func page(t *testing.T) run.Page {
	t.Helper()
	p, err := run.NewPage("https://example.com/", "会員トップ", "page-agent/1", "[3]<a >契約情報 />")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func decisionOf(t *testing.T, spec run.ActionSpec) run.Decision {
	t.Helper()
	a, err := run.NewAction(spec)
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a, Model: "test"}
}

func operateDecision(t *testing.T, target int) run.Decision {
	t.Helper()
	return decisionOf(t, run.ActionSpec{
		Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &target}, Label: "契約情報を開く", Message: "契約情報から変えられます",
	})
}

func requestDecision(t *testing.T) run.Decision {
	t.Helper()
	return decisionOf(t, run.ActionSpec{Type: run.Request, Targets: []int{3}, Label: "新しい住所を入力", Message: "新しい住所を入力してください"})
}

func askDecision(t *testing.T) run.Decision {
	t.Helper()
	return decisionOf(t, run.ActionSpec{Type: run.Ask, Message: "どちらの住所ですか", Options: []run.Option{{Label: "契約者の住所"}, {Label: "請求書の送付先"}}})
}

func finishDecision(t *testing.T) run.Decision {
	t.Helper()
	return decisionOf(t, run.ActionSpec{Type: run.Finish, Message: "送付先を変更しました", Outcome: run.Achieved})
}

func eventOf(t *testing.T, spec run.EventSpec) run.Event {
	t.Helper()
	e, err := run.NewEvent(spec)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func operatedEvent(t *testing.T) run.Event {
	t.Helper()
	return eventOf(t, run.EventSpec{Type: run.Operated, Succeeded: new(true)})
}

func goalEvent(t *testing.T, goal string) run.Event {
	t.Helper()
	return eventOf(t, run.EventSpec{Type: run.GoalEvent, Goal: goal})
}

func optionAnswer(t *testing.T, index int) run.Answer {
	t.Helper()
	a, err := run.NewOptionAnswer(index)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// seedRun は、operate のステップを n 個持つ Run "run-1" を repo に保存する。
// 目的を受け取るステップは、最初のステップと、番号が goalSteps に含まれるステップである。
func seedRun(t *testing.T, repo *fakeRepository, n int, goalSteps ...int) {
	t.Helper()
	steps := make([]run.Step, 0, n)
	for i := 1; i <= n; i++ {
		event := operatedEvent(t)
		if i == 1 {
			event = goalEvent(t, "送付先を変えたい")
		}
		for _, g := range goalSteps {
			if g == i {
				event = goalEvent(t, "請求書の宛名を変えたい")
			}
		}
		s, err := run.RestoreStep(run.StoredStep{
			Base: i - 1, Event: event, URL: "https://example.com/", Title: "会員トップ", Format: "page-agent/1",
			TargetTexts: []string{"契約情報"}, Decision: operateDecision(t, 3),
		})
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, s)
	}
	r, err := run.Restore("run-1", steps, 1, now.Add(run.Lifetime))
	if err != nil {
		t.Fatal(err)
	}
	repo.runs["run-1"] = r
}

func TestRunService_StartRun(t *testing.T) {
	// arrange
	tests := []struct {
		name      string
		goal      string
		target    int
		saveErr   error
		wantErr   error
		wantCalls int
	}{
		{"操作を判断したとき、Runを保存してrun_idとステップの番号1と操作を返す", "送付先を変えたい", 3, nil, nil, 1},
		{"目的が空白のみのとき、LLMを呼ばずにErrInvalidInputを返す", " ", 3, nil, run.ErrInvalidInput, 0},
		{"要素のインデックスが画面にないとき、保存せずにErrTargetNotOnPageを返す", "送付先を変えたい", 99, nil, run.ErrTargetNotOnPage, 1},
		{"保存で競合したとき、ErrConflictを返す", "送付先を変えたい", 3, run.ErrConflict, run.ErrConflict, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			nav := &fakeNavigator{decision: operateDecision(t, tt.target)}
			repo := newFakeRepository()
			repo.saveErr = tt.saveErr
			s := usecase.NewRunService(repo, nav, &fakeClock{now: now}, fakeIDs{})

			// act
			got, err := s.StartRun(context.Background(), tt.goal, page(t))

			// assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(nav.inputs) != tt.wantCalls {
				t.Fatalf("LLM を呼んだ回数 = %d, want %d", len(nav.inputs), tt.wantCalls)
			}
			if err != nil {
				if repo.saves != 0 {
					t.Fatal("失敗したのに保存している")
				}
				return
			}
			if got.RunID != "run-1" || got.Step != 1 || got.Decision.Action.Type() != run.Operate || repo.runs["run-1"] == nil {
				t.Fatalf("result = %+v, saved = %v", got, repo.runs["run-1"] != nil)
			}
		})
	}

	t.Run("Runを開始したとき、目的とgoalの出来事を渡し、前の操作と履歴を空にしてLLMを呼ぶ", func(t *testing.T) {
		// arrange
		nav := &fakeNavigator{decision: operateDecision(t, 3)}
		s := usecase.NewRunService(newFakeRepository(), nav, &fakeClock{now: now}, fakeIDs{})

		// act
		_, err := s.StartRun(context.Background(), "送付先を変えたい", page(t))

		// assert
		if err != nil || len(nav.inputs) != 1 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
		in := nav.inputs[0]
		if in.Goal != "送付先を変えたい" || in.Event.Type != run.GoalEvent || in.PreviousAction != "" || len(in.History) != 0 {
			t.Fatalf("LLM への入力 = %+v", in)
		}
	})

	t.Run("LLMがprevious_doneを返したとき、前の操作がないため結果に含めない", func(t *testing.T) {
		// arrange
		d := operateDecision(t, 3)
		d.PreviousDone = new(true)
		s := usecase.NewRunService(newFakeRepository(), &fakeNavigator{decision: d}, &fakeClock{now: now}, fakeIDs{})

		// act
		got, err := s.StartRun(context.Background(), "送付先を変えたい", page(t))

		// assert
		if err != nil || got.Decision.PreviousDone != nil {
			t.Fatalf("err = %v, PreviousDone = %v", err, got.Decision.PreviousDone)
		}
	})

	t.Run("LLMが過負荷のとき、保存せずにBusyErrorを返す", func(t *testing.T) {
		// arrange
		nav := &fakeNavigator{err: &run.BusyError{RetryAfter: time.Second}}
		repo := newFakeRepository()
		s := usecase.NewRunService(repo, nav, &fakeClock{now: now}, fakeIDs{})

		// act
		_, err := s.StartRun(context.Background(), "送付先を変えたい", page(t))

		// assert
		if _, ok := errors.AsType[*run.BusyError](err); !ok || repo.saves != 0 {
			t.Fatalf("err = %v, saves = %d", err, repo.saves)
		}
	})
}

func TestRunService_ContinueRun(t *testing.T) {
	// setup は、最初の操作を decision とする Run "run-1" を開始し、LLM への入力の記録を空にして返す。
	setup := func(t *testing.T, decision run.Decision) (*fakeRepository, *fakeNavigator, *fakeClock, *usecase.RunService) {
		t.Helper()
		repo := newFakeRepository()
		nav := &fakeNavigator{decision: decision}
		clock := &fakeClock{now: now}
		s := usecase.NewRunService(repo, nav, clock, fakeIDs{})
		if _, err := s.StartRun(context.Background(), "送付先を変えたい", page(t)); err != nil {
			t.Fatal(err)
		}
		nav.inputs = nil
		nav.decision = operateDecision(t, 3)
		return repo, nav, clock, s
	}

	t.Run("operateの後にoperatedを送ったとき、目的と出来事と履歴を渡してLLMを呼び、ステップの番号2を返して保存する", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t, operateDecision(t, 3))

		// act
		got, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t))

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got.RunID != "run-1" || got.Step != 2 {
			t.Fatalf("result = %+v", got)
		}
		if len(nav.inputs) != 1 {
			t.Fatalf("LLM を呼んだ回数 = %d", len(nav.inputs))
		}
		in := nav.inputs[0]
		if in.Goal != "送付先を変えたい" || in.Event.Type != run.Operated || !in.Event.Succeeded || in.PreviousAction != run.Operate || len(in.History) != 1 {
			t.Fatalf("LLM への入力 = %+v", in)
		}
		if steps := repo.runs["run-1"].Steps(); len(steps) != 2 || steps[1].Base() != 1 {
			t.Fatalf("保存したステップの数 = %d", len(steps))
		}
	})

	// arrange
	invalidTests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		base     int
		event    func(t *testing.T) run.Event
	}{
		{"baseが0のとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", operateDecision3, 0, operatedEvent},
		{"baseが負のとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", operateDecision3, -1, operatedEvent},
		{"baseがまだないステップの番号のとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", operateDecision3, 2, operatedEvent},
		{"operateの後にcompletedを送ったとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", operateDecision3, 1, completedEvent},
		{"requestの後にoperatedを送ったとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", requestDecision, 1, operatedEvent},
		{"finishの後にskippedを送ったとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", finishDecision, 1, skippedEvent},
		{"operateの後にansweredを送ったとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", operateDecision3, 1, answeredEvent},
	}
	for _, tt := range invalidTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			repo, nav, _, s := setup(t, tt.decision(t))
			saves := repo.saves

			// act
			_, err := s.ContinueRun(context.Background(), "run-1", tt.base, tt.event(t), page(t))

			// assert
			if !errors.Is(err, run.ErrInvalidInput) || len(nav.inputs) != 0 || repo.saves != saves {
				t.Fatalf("err = %v, LLM を呼んだ回数 = %d, 保存した回数 = %d", err, len(nav.inputs), repo.saves-saves)
			}
		})
	}

	t.Run("askの選択肢にない番号で回答したとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t, askDecision(t))
		event := eventOf(t, run.EventSpec{Type: run.Answered, Answer: optionAnswer(t, 2)})
		saves := repo.saves

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, event, page(t))

		// assert
		if !errors.Is(err, run.ErrInvalidInput) || len(nav.inputs) != 0 || repo.saves != saves {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d, 保存した回数 = %d", err, len(nav.inputs), repo.saves-saves)
		}
	})

	t.Run("askに選択肢の番号で回答したとき、選択肢の文言を出来事の回答としてLLMに渡す", func(t *testing.T) {
		// arrange
		_, nav, _, s := setup(t, askDecision(t))
		event := eventOf(t, run.EventSpec{Type: run.Answered, Answer: optionAnswer(t, 1)})

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, event, page(t))

		// assert
		if err != nil || len(nav.inputs) != 1 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
		if got := nav.inputs[0]; got.Event.Type != run.Answered || got.Event.Answer != "請求書の送付先" || got.PreviousAction != run.Ask {
			t.Fatalf("LLM への入力 = %+v", got)
		}
	})

	t.Run("finishの後に新しい目的を送ったとき、新しい目的をLLMに渡す", func(t *testing.T) {
		// arrange
		_, nav, _, s := setup(t, finishDecision(t))

		// act
		got, err := s.ContinueRun(context.Background(), "run-1", 1, goalEvent(t, "請求書の宛名を変えたい"), page(t))

		// assert
		if err != nil || got.Step != 2 || len(nav.inputs) != 1 {
			t.Fatalf("err = %v, step = %d, LLM を呼んだ回数 = %d", err, got.Step, len(nav.inputs))
		}
		if in := nav.inputs[0]; in.Goal != "請求書の宛名を変えたい" || in.Event.Type != run.GoalEvent {
			t.Fatalf("LLM への入力 = %+v", in)
		}
	})

	t.Run("baseが最後のステップの1つ前のとき、最後のステップを表示されなかったステップにして保存する", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t, operateDecision(t, 3))
		if _, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t)); err != nil {
			t.Fatal(err)
		}
		nav.inputs = nil
		changed := eventOf(t, run.EventSpec{Type: run.Changed})

		// act
		got, err := s.ContinueRun(context.Background(), "run-1", 1, changed, page(t))

		// assert
		if err != nil || got.Step != 3 || len(nav.inputs) != 1 {
			t.Fatalf("err = %v, step = %d, LLM を呼んだ回数 = %d", err, got.Step, len(nav.inputs))
		}
		if h := nav.inputs[0].History; len(h) != 2 || !h[1].Hidden {
			t.Fatalf("LLM に渡した履歴 = %+v", h)
		}
		if steps := repo.runs["run-1"].Steps(); len(steps) != 3 || !steps[1].Hidden() || steps[2].Base() != 1 {
			t.Fatalf("保存したステップ = %+v", steps)
		}
	})

	// arrange
	previousDoneTests := []struct {
		name     string
		decision func(t *testing.T) run.Decision
		event    func(t *testing.T) run.Event
		want     *bool
	}{
		{"baseの操作がrequestのとき、LLMが返したprevious_doneを結果に含める", requestDecision, completedEvent, new(true)},
		{"baseの操作がoperateのとき、LLMが返したprevious_doneを結果に含めない", operateDecision3, operatedEvent, nil},
	}
	for _, tt := range previousDoneTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			repo, nav, _, s := setup(t, tt.decision(t))
			nav.decision.PreviousDone = new(true)

			// act
			got, err := s.ContinueRun(context.Background(), "run-1", 1, tt.event(t), page(t))

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if !equalBoolPtr(got.Decision.PreviousDone, tt.want) {
				t.Fatalf("PreviousDone = %v, want %v", got.Decision.PreviousDone, tt.want)
			}
			if saved := repo.runs["run-1"].Steps()[1].Decision().PreviousDone; !equalBoolPtr(saved, tt.want) {
				t.Fatalf("保存した PreviousDone = %v, want %v", saved, tt.want)
			}
		})
	}

	// arrange
	limitTests := []struct {
		name      string
		steps     int
		goalSteps []int
		event     func(t *testing.T) run.Event
		wantErr   error
	}{
		{"Runのステップが98のとき、LLMを呼んで保存する", run.MaxSteps - 1, []int{30, 59, 88}, newGoalEvent, nil},
		{"Runのステップが上限の99のとき、新しい目的でもLLMを呼ばず、保存せずにErrLimitExceededを返す", run.MaxSteps, []int{30, 59, 88}, newGoalEvent, run.ErrLimitExceeded},
		{"目的のステップが29のとき、LLMを呼んで保存する", run.MaxGoalSteps - 1, nil, operatedEvent, nil},
		{"目的のステップが上限の30のとき、LLMを呼ばず、保存せずにErrLimitExceededを返す", run.MaxGoalSteps, nil, operatedEvent, run.ErrLimitExceeded},
		{"目的のステップが上限の30で新しい目的を送ったとき、LLMを呼んで保存する", run.MaxGoalSteps, nil, newGoalEvent, nil},
	}
	for _, tt := range limitTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			repo := newFakeRepository()
			seedRun(t, repo, tt.steps, tt.goalSteps...)
			nav := &fakeNavigator{decision: operateDecision(t, 3)}
			s := usecase.NewRunService(repo, nav, &fakeClock{now: now}, fakeIDs{})

			// act
			_, err := s.ContinueRun(context.Background(), "run-1", tt.steps, tt.event(t), page(t))

			// assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			wantCalls, wantSaves := 1, 1
			if tt.wantErr != nil {
				wantCalls, wantSaves = 0, 0
			}
			if len(nav.inputs) != wantCalls || repo.saves != wantSaves {
				t.Fatalf("LLM を呼んだ回数 = %d, 保存した回数 = %d", len(nav.inputs), repo.saves)
			}
		})
	}

	t.Run("Runを続けたとき、有効期限を続けた時刻から延長して保存する", func(t *testing.T) {
		// arrange
		repo, _, clock, s := setup(t, operateDecision(t, 3))
		clock.now = now.Add(30 * time.Minute)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t))

		// assert
		if got := repo.runs["run-1"].ExpiresAt(); err != nil || !got.Equal(clock.now.Add(run.Lifetime)) {
			t.Fatalf("err = %v, ExpiresAt() = %v", err, got)
		}
	})

	t.Run("保存で競合したとき、ErrConflictを返す", func(t *testing.T) {
		// arrange
		repo, _, _, s := setup(t, operateDecision(t, 3))
		repo.saveErr = run.ErrConflict

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t))

		// assert
		if !errors.Is(err, run.ErrConflict) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("LLMが使えないとき、保存せずにErrNavigatorUnavailableを返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t, operateDecision(t, 3))
		nav.err = run.ErrNavigatorUnavailable

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t))

		// assert
		if !errors.Is(err, run.ErrNavigatorUnavailable) || repo.saves != 1 {
			t.Fatalf("err = %v, saves = %d", err, repo.saves)
		}
		if n := len(repo.runs["run-1"].Steps()); n != 1 {
			t.Fatalf("保存したステップの数 = %d", n)
		}
	})

	t.Run("Runがないとき、LLMを呼ばずにErrNotFoundを返す", func(t *testing.T) {
		// arrange
		_, nav, _, s := setup(t, operateDecision(t, 3))

		// act
		_, err := s.ContinueRun(context.Background(), "unknown", 1, operatedEvent(t), page(t))

		// assert
		if !errors.Is(err, run.ErrNotFound) || len(nav.inputs) != 0 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
	})

	t.Run("有効期限が過ぎたとき、LLMを呼ばずにErrNotFoundを返す", func(t *testing.T) {
		// arrange
		_, nav, clock, s := setup(t, operateDecision(t, 3))
		clock.now = now.Add(run.Lifetime)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 1, operatedEvent(t), page(t))

		// assert
		if !errors.Is(err, run.ErrNotFound) || len(nav.inputs) != 0 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
	})

	t.Run("有効期限が過ぎ、baseも不正なとき、ErrNotFoundを返す", func(t *testing.T) {
		// arrange
		_, _, clock, s := setup(t, operateDecision(t, 3))
		clock.now = now.Add(run.Lifetime)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", 5, operatedEvent(t), page(t))

		// assert
		if !errors.Is(err, run.ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

// operateDecision3 は、要素のインデックス3をクリックする operate の Decision を返す。
func operateDecision3(t *testing.T) run.Decision {
	t.Helper()
	return operateDecision(t, 3)
}

func completedEvent(t *testing.T) run.Event {
	t.Helper()
	return eventOf(t, run.EventSpec{Type: run.Completed})
}

func skippedEvent(t *testing.T) run.Event {
	t.Helper()
	return eventOf(t, run.EventSpec{Type: run.Skipped})
}

func answeredEvent(t *testing.T) run.Event {
	t.Helper()
	return eventOf(t, run.EventSpec{Type: run.Answered, Answer: optionAnswer(t, 0)})
}

func newGoalEvent(t *testing.T) run.Event {
	t.Helper()
	return goalEvent(t, "解約したい")
}

// equalBoolPtr は、a と b がともに nil か、同じ値を指すかを返す。
func equalBoolPtr(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
