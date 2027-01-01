package llm

import (
	"context"
	"slices"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// stubClickLimit は、Stub が要素をクリックさせる回数を表す。
const stubClickLimit = 3

// Stub は、LLM を呼ばずに、画面の最初の要素をクリックさせる Navigator を表す。
type Stub struct{}

var _ run.Navigator = Stub{}

// Decide は、画面の最初の要素をクリックする操作を返す。
// 最初の要素がないか、1つの目的でクリックさせる回数を超えた場合は、目的を達成したことを伝える。
func (Stub) Decide(_ context.Context, input run.NavigationInput) (run.Decision, error) {
	decision := run.Decision{Model: "stub", PromptVersion: "stub"}
	if targets := input.Page.Targets(); len(targets) > 0 && goalSteps(input) < stubClickLimit {
		a, err := run.NewAction(run.ActionSpec{
			Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &targets[0]},
			Label: "最初の要素を押す", Message: "（スタブ）画面の最初の要素を押します",
		})
		if err != nil {
			return run.Decision{}, err
		}
		decision.Action = a
		return decision, nil
	}
	a, err := run.NewAction(run.ActionSpec{Type: run.Finish, Outcome: run.Achieved, Message: "（スタブ）目的を達成しました"})
	if err != nil {
		return run.Decision{}, err
	}
	decision.Action = a
	return decision, nil
}

// goalSteps は、いまの目的を受け取ってから判断したステップの数を返す。
func goalSteps(input run.NavigationInput) int {
	if input.Event.Type == run.GoalEvent {
		return 0
	}
	for i, h := range slices.Backward(input.History) {
		if h.Event.Type == run.GoalEvent {
			return len(input.History) - i
		}
	}
	return len(input.History)
}
