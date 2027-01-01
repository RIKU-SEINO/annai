// Package run は、利用者が目的を達成するまでの進み具合（Run）と、そのルールを持つ。
package run

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Lifetime は、最後の更新から Run が使えなくなるまでの時間を表す。
const Lifetime = time.Hour

// MaxSteps は、1つの Run に足せる手順の数の上限を表す。
const MaxSteps = 30

// MaxGoalLength は、目的の文の文字数の上限を表す。
const MaxGoalLength = 500

// ID は、Run を見分ける値を表す。
type ID string

// IDGenerator は、新しい ID を作る部品を表す。
type IDGenerator interface {
	// NewID は、新しい ID を生成する。
	NewID() ID
}

// Run は、利用者が1つの目的を達成するまでの一連のやり取り（集約）を表す。
type Run struct {
	id        ID
	goal      string
	steps     []Step
	version   int
	expiresAt time.Time
}

// Start は、新しい Run を生成する。
func Start(id ID, goal string, now time.Time) (*Run, error) {
	return Restore(id, goal, nil, 0, now.Add(Lifetime))
}

// Restore は、保存した値から Run を生成する。
func Restore(id ID, goal string, steps []Step, version int, expiresAt time.Time) (*Run, error) {
	if strings.TrimSpace(string(id)) == "" {
		return nil, fmt.Errorf("empty id: %w", ErrInvalidInput)
	}
	if strings.TrimSpace(goal) == "" {
		return nil, fmt.Errorf("empty goal: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(goal) > MaxGoalLength {
		return nil, fmt.Errorf("goal too long: %w", ErrInvalidInput)
	}
	if version < 0 {
		return nil, fmt.Errorf("negative version: %w", ErrInvalidInput)
	}
	return &Run{id: id, goal: goal, steps: append([]Step(nil), steps...), version: version, expiresAt: expiresAt}, nil
}

// ID は、Run の ID を返す。
func (r *Run) ID() ID { return r.id }

// Goal は、利用者の目的の文を返す。
func (r *Run) Goal() string { return r.goal }

// Steps は、これまでの手順の写しを返す。
func (r *Run) Steps() []Step { return append([]Step(nil), r.steps...) }

// Version は、保存したときのバージョンを返す。
func (r *Run) Version() int { return r.version }

// ExpiresAt は、Run を消す期限を返す。
func (r *Run) ExpiresAt() time.Time { return r.expiresAt }

// IsExpired は、now の時点で期限が過ぎたかを返す。
// 保存先は期限ちょうどに消すとは限らないため、読むたびに確かめる。
func (r *Run) IsExpired(now time.Time) bool {
	return !now.Before(r.expiresAt)
}

// IsEnded は、最後の手順の操作で Run が終わったかを返す。
func (r *Run) IsEnded() bool {
	return len(r.steps) > 0 && r.steps[len(r.steps)-1].decision.Action.Type().Ends()
}

// RecordResult は、最後の手順に操作の結果 result と、ask への答え answer を記録する。
func (r *Run) RecordResult(result StepResult, answer Answer) error {
	if len(r.steps) == 0 {
		return ErrNoStep
	}
	if r.IsEnded() {
		return ErrRunEnded
	}
	if _, err := ParseStepResult(string(result)); err != nil {
		return err
	}
	last := len(r.steps) - 1
	if err := checkAnswer(r.steps[last].decision.Action, answer); err != nil {
		return err
	}
	r.steps[last] = r.steps[last].withResult(result, answer)
	return nil
}

// NavigationInput は、新しい画面 page について Navigator に渡す NavigationInput を生成する。
func (r *Run) NavigationInput(page Page) NavigationInput {
	history := make([]HistoryItem, 0, len(r.steps))
	for _, s := range r.steps {
		history = append(history, s.historyItem())
	}
	return NavigationInput{Goal: r.goal, Page: page, History: history}
}

// CheckStepLimit は、手順をもう1つ足せなければ、ErrLimitExceeded を包んだエラーを返す。
func (r *Run) CheckStepLimit() error {
	if len(r.steps) >= MaxSteps {
		return fmt.Errorf("run has %d steps: %w", MaxSteps, ErrLimitExceeded)
	}
	return nil
}

// AddStep は、画面と、そこで決めた操作を手順に足し、期限を延ばす。
func (r *Run) AddStep(page Page, decision Decision, now time.Time) error {
	if r.IsEnded() {
		return ErrRunEnded
	}
	if err := r.CheckStepLimit(); err != nil {
		return err
	}
	step, err := newStep(page, decision)
	if err != nil {
		return err
	}
	r.steps = append(r.steps, step)
	r.expiresAt = now.Add(Lifetime)
	return nil
}
