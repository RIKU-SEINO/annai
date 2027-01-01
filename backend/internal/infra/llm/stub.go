package llm

import (
	"context"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// stubClickLimit は、Stub が要素をクリックさせる回数を表す。
const stubClickLimit = 3

// Stub は、LLM を呼ばずに、画面の最初の要素をクリックさせる Navigator を表す。
type Stub struct{}

var _ run.Navigator = Stub{}

// Decide は、画面の最初の要素をクリックする操作を返す。
func (Stub) Decide(_ context.Context, input run.NavigationInput) (run.Decision, error) {
	decision := run.Decision{Model: "stub", PromptVersion: "stub"}
	if targets := input.Page.Targets(); len(targets) > 0 && len(input.History) < stubClickLimit {
		target := targets[0]
		a, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Label: "最初の要素を押す", Message: "（スタブ）画面の最初の要素を押します"})
		if err != nil {
			return run.Decision{}, err
		}
		decision.Action = a
		return decision, nil
	}
	a, err := run.NewAction(run.ActionSpec{Type: run.Finish, Message: "（スタブ）案内を終えます"})
	if err != nil {
		return run.Decision{}, err
	}
	decision.Action = a
	return decision, nil
}
