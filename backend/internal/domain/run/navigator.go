package run

import (
	"context"
	"time"
)

// Navigator は、目的、画面、履歴から次の操作を1つ判断するコンポーネントを表す。
type Navigator interface {
	// Decide は、input から次の操作を判断し、Decision を返す。
	Decide(ctx context.Context, input NavigationInput) (Decision, error)
}

// NavigationInput は、Navigator に渡す目的、画面、履歴を表す。
type NavigationInput struct {
	Goal    string
	Page    Page
	History []HistoryItem
}

// HistoryItem は、履歴の中の1つのステップを表す。
type HistoryItem struct {
	Title      string
	ActionType ActionType
	TargetText string
	Value      string
	Result     StepResult
	Note       string
	// Message は、ask の質問か、request の依頼の内容を表す。
	Message string
	// Answer は、ask への利用者の回答を表す。
	// 選択肢を選んだときは、選択肢の文言が入る。
	Answer string
}

// Decision は、Navigator が判断した操作と、そのときの記録を表す。
type Decision struct {
	Action Action
	// Note は、画面から得た、目的の達成に必要な情報を表す。
	Note          string
	Model         string
	Effort        string
	PromptVersion string
	InputTokens   int
	OutputTokens  int
	Duration      time.Duration
}
