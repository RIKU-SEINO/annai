package run

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxAnswerLength は、利用者が自由に書いた答えの文字数の上限を表す。
const MaxAnswerLength = 500

// Answer は、ask への利用者の答えを表す。
// ゼロ値は、答えがないことを表す。
type Answer struct {
	option    int
	hasOption bool
	text      string
}

// NewOptionAnswer は、選択肢の番号 index（0 から）を選んだ Answer を生成する。
func NewOptionAnswer(index int) (Answer, error) {
	if index < 0 {
		return Answer{}, fmt.Errorf("negative option index: %w", ErrInvalidInput)
	}
	return Answer{option: index, hasOption: true}, nil
}

// NewTextAnswer は、自由に書いた text の Answer を生成する。
func NewTextAnswer(text string) (Answer, error) {
	if strings.TrimSpace(text) == "" {
		return Answer{}, fmt.Errorf("empty answer: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(text) > MaxAnswerLength {
		return Answer{}, fmt.Errorf("answer too long: %w", ErrInvalidInput)
	}
	return Answer{text: text}, nil
}

// IsZero は、答えがないかを返す。
func (a Answer) IsZero() bool { return !a.hasOption && a.text == "" }

// Option は、選んだ選択肢の番号を返す。
func (a Answer) Option() (index int, ok bool) { return a.option, a.hasOption }

// Text は、自由に書いた答えを返す。
func (a Answer) Text() string { return a.text }

// checkAnswer は、action への答え answer がルールに合わなければ、ErrInvalidInput を包んだエラーを返す。
func checkAnswer(action Action, answer Answer) error {
	if answer.IsZero() {
		return nil
	}
	if action.Type() != Ask {
		return fmt.Errorf("answer to %s: %w", action.Type(), ErrInvalidInput)
	}
	if i, ok := answer.Option(); ok && i >= len(action.options) {
		return fmt.Errorf("option index %d out of range: %w", i, ErrInvalidInput)
	}
	return nil
}

// answerText は、action への答え answer を、履歴に使う文にしたものを返す。
func answerText(action Action, answer Answer) string {
	if i, ok := answer.Option(); ok && i < len(action.options) {
		return action.options[i].Label
	}
	return answer.Text()
}
