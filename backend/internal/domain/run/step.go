package run

import (
	"fmt"
	"unicode/utf8"
)

// maxTargetTextLength は、手順に残す、押した要素の文言の長さ（文字数）の上限を表す。
const maxTargetTextLength = 100

// MaxNoteLength は、Decision.Note の文字数の上限を表す。
const MaxNoteLength = 200

// Step は、1つの画面と、そこで決めた操作と、その結果を表す。
type Step struct {
	url        string
	title      string
	format     string
	targetText string
	decision   Decision
	result     StepResult
	answer     Answer
}

// StoredStep は、保存した Step の値を表す。
type StoredStep struct {
	URL    string
	Title  string
	Format string
	// TargetText は、押した要素の文言を表す。
	TargetText string
	Decision   Decision
	// Result は、操作の結果を表す。
	Result StepResult
	// Answer は、ask への答えを表す。
	Answer Answer
}

// newStep は、画面 page で決めた操作 decision から、結果がまだ届いていない Step を生成する。
func newStep(page Page, decision Decision) (Step, error) {
	targetText := ""
	if t, ok := decision.Action.Target(); ok {
		if !page.Has(t) {
			return Step{}, fmt.Errorf("target %d not on page: %w", t, ErrTargetNotOnPage)
		}
		targetText = truncate(page.targetText(t), maxTargetTextLength)
	}
	return RestoreStep(StoredStep{URL: page.URL(), Title: page.Title(), Format: page.Format(), TargetText: targetText, Decision: decision})
}

// RestoreStep は、保存した値 s から Step を生成する。
func RestoreStep(s StoredStep) (Step, error) {
	a := s.Decision.Action
	if a.Type() == "" {
		return Step{}, fmt.Errorf("empty action: %w", ErrInvalidAction)
	}
	if utf8.RuneCountInString(s.Decision.Note) > MaxNoteLength {
		return Step{}, fmt.Errorf("note too long: %w", ErrInvalidAction)
	}
	if _, hasTarget := a.Target(); hasTarget != (s.TargetText != "") {
		return Step{}, fmt.Errorf("target text does not match target: %w", ErrInvalidInput)
	}
	stepURL, err := normalizeURL(s.URL)
	if err != nil {
		return Step{}, err
	}
	if err := checkFormat(s.Format); err != nil {
		return Step{}, err
	}
	if s.Result != "" {
		if _, err := ParseStepResult(string(s.Result)); err != nil {
			return Step{}, fmt.Errorf("step result: %w", err)
		}
	}
	if s.Result == "" && !s.Answer.IsZero() {
		return Step{}, fmt.Errorf("answer without result: %w", ErrInvalidInput)
	}
	if err := checkAnswer(a, s.Answer); err != nil {
		return Step{}, err
	}
	return Step{url: stepURL, title: s.Title, format: s.Format, targetText: s.TargetText, decision: s.Decision, result: s.Result, answer: s.Answer}, nil
}

// URL は、手順の画面の URL を返す。
func (s Step) URL() string { return s.url }

// Title は、手順の画面の題を返す。
func (s Step) Title() string { return s.title }

// Format は、手順の画面の読み取り方を返す。
func (s Step) Format() string { return s.format }

// TargetText は、押した要素の文言を返す。
func (s Step) TargetText() string { return s.targetText }

// Decision は、手順で決めた操作と記録を返す。
func (s Step) Decision() Decision { return s.decision }

// Result は、操作の結果を返す。
func (s Step) Result() StepResult { return s.result }

// Answer は、ask への答えを返す。
func (s Step) Answer() Answer { return s.answer }

// withResult は、結果を r、答えを answer にした Step を返す。
func (s Step) withResult(r StepResult, answer Answer) Step {
	s.result, s.answer = r, answer
	return s
}

// historyItem は、手順を HistoryItem にしたものを返す。
func (s Step) historyItem() HistoryItem {
	a := s.decision.Action
	item := HistoryItem{Title: s.title, ActionType: a.Type(), TargetText: s.targetText, Value: a.Value(), Result: s.result, Note: s.decision.Note}
	switch a.Type() {
	case Ask:
		item.Message = a.Message()
		item.Answer = answerText(a, s.answer)
	case Request:
		item.Message = a.Message()
	}
	return item
}

// truncate は、s を先頭から limit 文字までにしたものを返す。
func truncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}

// StepResult は、前の操作をした後どうなったかを表す。
type StepResult string

const (
	// Done は、操作を終えたことを表す。
	Done StepResult = "done"
	// Skipped は、示した操作がされなかったことを表す。
	Skipped StepResult = "skipped"
	// Failed は、代行した操作が効かなかったことを表す。
	Failed StepResult = "failed"
)

// ParseStepResult は、s から StepResult を生成する。
func ParseStepResult(s string) (StepResult, error) {
	switch r := StepResult(s); r {
	case Done, Skipped, Failed:
		return r, nil
	default:
		return "", fmt.Errorf("unknown step result: %w", ErrInvalidInput)
	}
}
