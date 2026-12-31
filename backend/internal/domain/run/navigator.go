package run

import (
	"context"
	"time"
)

// Navigator は、目的、画面、履歴から次の操作を1つ決める部品を表す。
type Navigator interface {
	// Decide は、input から次の操作を決め、Decision を返す。
	Decide(ctx context.Context, input NavigationInput) (Decision, error)
}

// NavigationInput は、Navigator に渡す目的、画面、履歴を表す。
type NavigationInput struct {
	Goal    string
	Page    Page
	History []HistoryItem
}

// HistoryItem は、これまでの手順の1つを表す。
type HistoryItem struct {
	Title      string
	ActionType ActionType
	TargetText string
	Value      string
	Result     StepResult
	Note       string
	// Message は、ask で聞いたことか、request で頼んだことを表す。
	Message string
	// Answer は、ask への利用者の答えを表す。選択肢を選んだときは、その文言になる。
	Answer string
}

// Decision は、Navigator が決めた操作と、そのときの記録を表す。
type Decision struct {
	Action Action
	// Note は、画面で分かった、目的に要ることを表す。
	Note          string
	Model         string
	Effort        string
	PromptVersion string
	InputTokens   int
	OutputTokens  int
	Duration      time.Duration
}
