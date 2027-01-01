package run

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxAnswerLength は、自由記述の回答の文字数の上限を表す。
const MaxAnswerLength = 500

// Answer は、ask への利用者の回答を表す。
// ゼロ値は、回答がないことを表す。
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

// NewTextAnswer は、自由記述の text の Answer を生成する。
func NewTextAnswer(text string) (Answer, error) {
	if strings.TrimSpace(text) == "" {
		return Answer{}, fmt.Errorf("empty answer: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(text) > MaxAnswerLength {
		return Answer{}, fmt.Errorf("answer too long: %w", ErrInvalidInput)
	}
	return Answer{text: text}, nil
}

// IsZero は、回答がないかを返す。
func (a Answer) IsZero() bool { return !a.hasOption && a.text == "" }

// Option は、選んだ選択肢の番号を返す。
func (a Answer) Option() (index int, ok bool) { return a.option, a.hasOption }

// Text は、自由記述の回答を返す。
func (a Answer) Text() string { return a.text }

// checkAnswer は、action への回答 answer がルールに合わなければ、ErrInvalidInput をラップしたエラーを返す。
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

// answerText は、action への回答 answer を、履歴に使う文に変換して返す。
func answerText(action Action, answer Answer) string {
	if i, ok := answer.Option(); ok && i < len(action.options) {
		return action.options[i].Label
	}
	return answer.Text()
}
