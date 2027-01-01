package run

import (
	"fmt"
	"unicode/utf8"
)

// maxTargetTextLength は、ステップに保持する、要素の文言の文字数の上限を表す。
const maxTargetTextLength = 100

// MaxNoteLength は、Decision.Note の文字数の上限を表す。
const MaxNoteLength = 200

// Step は、前の表示の後に起きた出来事、そのときの画面、その画面で判断した操作を表す。
type Step struct {
	base        int
	event       Event
	url         string
	title       string
	format      string
	targetTexts []string
	decision    Decision
	hidden      bool
}

// StoredStep は、保存した Step の値を表す。
type StoredStep struct {
	// Base は、このステップを判断したときに、クライアントが最後に表示していたステップの番号を表す。
	// Run の最初のステップでは 0 になる。
	Base   int
	Event  Event
	URL    string
	Title  string
	Format string
	// TargetTexts は、操作した要素か、枠で囲んだ要素の文言を表す。
	TargetTexts []string
	Decision    Decision
	// Hidden は、判断が利用者に表示されなかったかを表す。
	Hidden bool
}

// newStep は、画面 page で判断した操作 decision から Step を生成する。
func newStep(base int, event Event, page Page, decision Decision) (Step, error) {
	targets := decision.Action.pageTargets()
	texts := make([]string, 0, len(targets))
	for _, t := range targets {
		if !page.Has(t) {
			return Step{}, fmt.Errorf("target %d not on page: %w", t, ErrTargetNotOnPage)
		}
		texts = append(texts, truncate(page.targetText(t), maxTargetTextLength))
	}
	return RestoreStep(StoredStep{
		Base: base, Event: event, URL: page.URL(), Title: page.Title(), Format: page.Format(), TargetTexts: texts, Decision: decision,
	})
}

// RestoreStep は、保存した値 s から Step を生成する。
func RestoreStep(s StoredStep) (Step, error) {
	if s.Decision.Action.Type() == "" {
		return Step{}, fmt.Errorf("empty action: %w", ErrInvalidAction)
	}
	if s.Event.Type() == "" {
		return Step{}, fmt.Errorf("empty event: %w", ErrInvalidInput)
	}
	if s.Base < 0 {
		return Step{}, fmt.Errorf("negative base: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(s.Decision.Note) > MaxNoteLength {
		return Step{}, fmt.Errorf("note too long: %w", ErrInvalidAction)
	}
	if len(s.TargetTexts) != len(s.Decision.Action.pageTargets()) {
		return Step{}, fmt.Errorf("target texts do not match targets: %w", ErrInvalidInput)
	}
	stepURL, err := normalizeURL(s.URL)
	if err != nil {
		return Step{}, err
	}
	if err := checkFormat(s.Format); err != nil {
		return Step{}, err
	}
	return Step{
		base: s.Base, event: s.Event, url: stepURL, title: s.Title, format: s.Format,
		targetTexts: append([]string(nil), s.TargetTexts...), decision: s.Decision, hidden: s.Hidden,
	}, nil
}

// Base は、このステップを判断したときに、クライアントが最後に表示していたステップの番号を返す。
func (s Step) Base() int { return s.base }

// Event は、このステップの判断の前に起きた出来事を返す。
func (s Step) Event() Event { return s.event }

// URL は、ステップの画面の URL を返す。
func (s Step) URL() string { return s.url }

// Title は、ステップの画面のタイトルを返す。
func (s Step) Title() string { return s.title }

// Format は、ステップの画面の取得形式を返す。
func (s Step) Format() string { return s.format }

// TargetTexts は、操作した要素か、枠で囲んだ要素の文言のコピーを返す。
func (s Step) TargetTexts() []string { return append([]string(nil), s.targetTexts...) }

// Decision は、ステップで判断した操作と記録を返す。
func (s Step) Decision() Decision { return s.decision }

// Hidden は、判断が利用者に表示されなかったかを返す。
func (s Step) Hidden() bool { return s.hidden }

// historyItem は、ステップを HistoryItem に変換して返す。
// event には、このステップの出来事を、履歴に使う形に変換したものを渡す。
func (s Step) historyItem(event HistoryEvent) HistoryItem {
	item := HistoryItem{Event: event, Hidden: s.hidden}
	if s.hidden {
		return item
	}
	a := s.decision.Action
	item.Title, item.ActionType, item.TargetTexts, item.Note = s.title, a.Type(), s.TargetTexts(), s.decision.Note
	if op, ok := a.Operation(); ok {
		item.OperationKind, item.Value, item.Confirm = op.Kind(), op.Value(), a.Confirm()
	}
	if a.Type() != Operate {
		item.Message = a.Message()
	}
	item.Outcome, item.Reason = a.Outcome(), a.Reason()
	return item
}

// truncate は、s を先頭から limit 文字までに切り詰めて返す。
func truncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}
