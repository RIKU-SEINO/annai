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
	return run.Restore(r.ID(), r.Goal(), r.Steps(), version, r.ExpiresAt())
}

func page(t *testing.T) run.Page {
	t.Helper()
	p, err := run.NewPage("https://example.com/", "会員トップ", "page-agent/1", "[3]<a >契約情報 />")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func clickDecision(t *testing.T, target int) run.Decision {
	t.Helper()
	a, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Label: "ここを押す", Message: "契約情報から変えられます"})
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a, Model: "test"}
}

func decisionOf(t *testing.T, spec run.ActionSpec) run.Decision {
	t.Helper()
	a, err := run.NewAction(spec)
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a, Model: "test"}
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
		{"操作を判断したとき、Runを保存して操作を返す", "送付先を変えたい", 3, nil, nil, 1},
		{"目的が空のとき、LLMを呼ばずにErrInvalidInputを返す", " ", 3, nil, run.ErrInvalidInput, 0},
		{"要素のインデックスが画面にないとき、保存せずにErrTargetNotOnPageを返す", "送付先を変えたい", 99, nil, run.ErrTargetNotOnPage, 1},
		{"保存で競合したとき、ErrConflictを返す", "送付先を変えたい", 3, run.ErrConflict, run.ErrConflict, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			nav := &fakeNavigator{decision: clickDecision(t, tt.target)}
			repo := newFakeRepository()
			repo.saveErr = tt.saveErr
			s := usecase.NewRunService(repo, nav, &fakeClock{now: now}, fakeIDs{})

			// act
			id, action, err := s.StartRun(context.Background(), tt.goal, page(t))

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
			if id != "run-1" || action.Type() != run.Click || repo.runs["run-1"] == nil {
				t.Fatalf("id = %q, action = %v, saved = %v", id, action.Type(), repo.runs["run-1"] != nil)
			}
		})
	}

	t.Run("LLMが過負荷のとき、保存せずにBusyErrorを返す", func(t *testing.T) {
		// arrange
		nav := &fakeNavigator{err: &run.BusyError{RetryAfter: time.Second}}
		repo := newFakeRepository()
		s := usecase.NewRunService(repo, nav, &fakeClock{now: now}, fakeIDs{})

		// act
		_, _, err := s.StartRun(context.Background(), "送付先を変えたい", page(t))

		// assert
		if _, ok := errors.AsType[*run.BusyError](err); !ok || repo.saves != 0 {
			t.Fatalf("err = %v, saves = %d", err, repo.saves)
		}
	})
}

func TestRunService_ContinueRun(t *testing.T) {
	setup := func(t *testing.T) (*fakeRepository, *fakeNavigator, *fakeClock, *usecase.RunService) {
		t.Helper()
		repo := newFakeRepository()
		nav := &fakeNavigator{decision: clickDecision(t, 3)}
		clock := &fakeClock{now: now}
		s := usecase.NewRunService(repo, nav, clock, fakeIDs{})
		if _, _, err := s.StartRun(context.Background(), "送付先を変えたい", page(t)); err != nil {
			t.Fatal(err)
		}
		nav.inputs = nil
		return repo, nav, clock, s
	}

	t.Run("Runがあるとき、前のステップに結果を記録し、履歴を渡して次の操作を返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if len(nav.inputs) != 1 || len(nav.inputs[0].History) != 1 {
			t.Fatalf("LLM への入力 = %+v", nav.inputs)
		}
		steps := repo.runs["run-1"].Steps()
		if len(steps) != 2 || steps[0].Result() != run.Done {
			t.Fatalf("ステップの数 = %d, 最初の結果 = %q", len(steps), steps[0].Result())
		}
	})

	t.Run("ステップの数が上限に達しているとき、LLMを呼ばずにErrLimitExceededを返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t)
		for range run.MaxSteps - 1 {
			if _, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t)); err != nil {
				t.Fatal(err)
			}
		}
		nav.inputs = nil
		saves := repo.saves

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrLimitExceeded) || len(nav.inputs) != 0 || repo.saves != saves {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d, 保存した回数 = %d", err, len(nav.inputs), repo.saves-saves)
		}
	})

	t.Run("前の操作がfinishのとき、LLMを呼ばずにErrRunEndedを返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t)
		nav.decision = decisionOf(t, run.ActionSpec{Type: run.Finish, Message: "変更は終わっています"})
		if _, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t)); err != nil {
			t.Fatal(err)
		}
		nav.inputs = nil
		saves := repo.saves

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrRunEnded) || len(nav.inputs) != 0 || repo.saves != saves {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d, 保存した回数 = %d", err, len(nav.inputs), repo.saves-saves)
		}
	})

	t.Run("askに回答したとき、回答を履歴に含めてLLMに渡す", func(t *testing.T) {
		// arrange
		_, nav, _, s := setup(t)
		nav.decision = decisionOf(t, run.ActionSpec{Type: run.Ask, Message: "どちらの住所ですか", Options: []run.Option{{Label: "契約者の住所"}, {Label: "請求書の送付先"}}})
		if _, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t)); err != nil {
			t.Fatal(err)
		}
		nav.inputs = nil
		answer, err := run.NewOptionAnswer(1)
		if err != nil {
			t.Fatal(err)
		}

		// act
		_, err = s.ContinueRun(context.Background(), "run-1", run.Done, answer, page(t))

		// assert
		if err != nil || len(nav.inputs) != 1 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
		if got := nav.inputs[0].History[1]; got.Message != "どちらの住所ですか" || got.Answer != "請求書の送付先" {
			t.Fatalf("History[1] = %+v", got)
		}
	})

	t.Run("ask以外に回答したとき、LLMを呼ばず、保存せずにErrInvalidInputを返す", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t)
		answer, err := run.NewTextAnswer("両方")
		if err != nil {
			t.Fatal(err)
		}
		saves := repo.saves

		// act
		_, err = s.ContinueRun(context.Background(), "run-1", run.Done, answer, page(t))

		// assert
		if !errors.Is(err, run.ErrInvalidInput) || len(nav.inputs) != 0 || repo.saves != saves {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d, 保存した回数 = %d", err, len(nav.inputs), repo.saves-saves)
		}
	})

	t.Run("Runを続けたとき、有効期限を続けた時刻から延長して保存する", func(t *testing.T) {
		// arrange
		repo, _, clock, s := setup(t)
		clock.now = now.Add(30 * time.Minute)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if got := repo.runs["run-1"].ExpiresAt(); err != nil || !got.Equal(clock.now.Add(run.Lifetime)) {
			t.Fatalf("err = %v, ExpiresAt() = %v", err, got)
		}
	})

	t.Run("保存で競合したとき、ErrConflictを返す", func(t *testing.T) {
		// arrange
		repo, _, _, s := setup(t)
		repo.saveErr = run.ErrConflict

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrConflict) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("LLMが失敗したとき、保存しない", func(t *testing.T) {
		// arrange
		repo, nav, _, s := setup(t)
		nav.err = run.ErrNavigatorUnavailable

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrNavigatorUnavailable) || repo.saves != 1 {
			t.Fatalf("err = %v, saves = %d", err, repo.saves)
		}
		if got := repo.runs["run-1"].Steps()[0].Result(); got != "" {
			t.Fatalf("保存していないのに結果が残っている: %q", got)
		}
	})

	t.Run("Runがないとき、LLMを呼ばずにErrNotFoundを返す", func(t *testing.T) {
		// arrange
		_, nav, _, s := setup(t)

		// act
		_, err := s.ContinueRun(context.Background(), "unknown", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrNotFound) || len(nav.inputs) != 0 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
	})

	t.Run("有効期限が過ぎたとき、LLMを呼ばずにErrNotFoundを返す", func(t *testing.T) {
		// arrange
		_, nav, clock, s := setup(t)
		clock.now = now.Add(time.Hour)

		// act
		_, err := s.ContinueRun(context.Background(), "run-1", run.Done, run.Answer{}, page(t))

		// assert
		if !errors.Is(err, run.ErrNotFound) || len(nav.inputs) != 0 {
			t.Fatalf("err = %v, LLM を呼んだ回数 = %d", err, len(nav.inputs))
		}
	})
}
