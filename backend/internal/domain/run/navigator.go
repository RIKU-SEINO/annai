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
	// Goal は、いまの目的を表す。
	Goal string
	// Event は、最後に表示した応答の後に起きた出来事を表す。
	Event HistoryEvent
	// PreviousAction は、最後に表示した操作の種類を表す。
	PreviousAction ActionType
	Page           Page
	History        []HistoryItem
}

// HistoryEvent は、履歴の中の1つの出来事を表す。
type HistoryEvent struct {
	Type EventType
	// Succeeded は、operated で、操作に成功したかを表す。
	Succeeded bool
	// Answer は、answered の回答を表す。
	// 選択肢を選んだときは、選択肢の文言が入る。
	Answer string
	// Goal は、goal の目的の文を表す。
	Goal string
}

// HistoryItem は、履歴の中の1つのステップを表す。
type HistoryItem struct {
	// Event は、このステップの判断の前に起きた出来事を表す。
	Event HistoryEvent
	// Hidden は、このステップの判断が、利用者に表示されなかったかを表す。
	// 表示されなかったときは、Event のみが意味を持つ。
	Hidden        bool
	Title         string
	ActionType    ActionType
	OperationKind OperationKind
	// Confirm は、operate を実行する前に利用者に確認したかを表す。
	Confirm bool
	// TargetTexts は、操作した要素か、枠で囲んだ要素の文言を表す。
	TargetTexts []string
	Value       string
	// Message は、request の依頼の内容、ask の質問、finish の結果を表す。
	Message string
	Outcome Outcome
	Reason  Reason
	Note    string
}

// Decision は、Navigator が判断した操作と、そのときの記録を表す。
type Decision struct {
	Action Action
	// PreviousDone は、最後に表示した request の依頼が済んだと判断したかを表す。
	PreviousDone *bool
	// Note は、画面から得た、目的の達成に必要な情報を表す。
	Note          string
	Model         string
	Effort        string
	PromptVersion string
	InputTokens   int
	OutputTokens  int
	Duration      time.Duration
}
