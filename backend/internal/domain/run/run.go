// Package run は、利用者が同じタブで続ける1つ以上の目的のやり取り（Run）と、そのルールを定義する。
package run

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Lifetime は、最後の更新から Run の有効期限までの時間を表す。
const Lifetime = time.Hour

// MaxSteps は、1つの Run に追加できるステップの数の上限を表す。
const MaxSteps = 99

// MaxGoalSteps は、1つの目的に追加できるステップの数の上限を表す。
const MaxGoalSteps = 30

// ID は、Run を識別する値を表す。
type ID string

// IDGenerator は、新しい ID を生成するコンポーネントを表す。
type IDGenerator interface {
	// NewID は、新しい ID を生成する。
	NewID() ID
}

// Run は、利用者が同じタブで「最初からやり直す」を押すまで続く、1つ以上の目的のやり取り（集約）を表す。
type Run struct {
	id        ID
	steps     []Step
	version   int
	expiresAt time.Time
}

// Turn は、クライアントから受け取った出来事と、そのときクライアントが最後に表示していたステップを表す。
// Run.NewTurn で検証してから、同じ Run の NavigationInput と AddStep に渡す。
type Turn struct {
	base  int
	event Event
	// steps は、Turn を生成したときの Run のステップの数を表す。
	// AddStep で、Turn を生成した後に Run が変わっていないかを確かめる。
	steps int
}

// Base は、クライアントが最後に表示していたステップの番号を返す。
func (t Turn) Base() int { return t.base }

// Start は、ステップのない新しい Run を生成する。
func Start(id ID, now time.Time) (*Run, error) {
	return Restore(id, nil, 0, now.Add(Lifetime))
}

// Restore は、保存した値から Run を生成する。
func Restore(id ID, steps []Step, version int, expiresAt time.Time) (*Run, error) {
	if strings.TrimSpace(string(id)) == "" {
		return nil, fmt.Errorf("empty id: %w", ErrInvalidInput)
	}
	if version < 0 {
		return nil, fmt.Errorf("negative version: %w", ErrInvalidInput)
	}
	if len(steps) > MaxSteps {
		return nil, fmt.Errorf("%d steps: %w", len(steps), ErrInvalidInput)
	}
	for i, s := range steps {
		if s.base >= i+1 {
			return nil, fmt.Errorf("step %d has base %d: %w", i+1, s.base, ErrInvalidInput)
		}
	}
	if len(steps) > 0 && steps[0].event.Type() != GoalEvent {
		return nil, fmt.Errorf("first step without goal: %w", ErrInvalidInput)
	}
	return &Run{id: id, steps: append([]Step(nil), steps...), version: version, expiresAt: expiresAt}, nil
}

// ID は、Run の ID を返す。
func (r *Run) ID() ID { return r.id }

// Steps は、これまでのステップのコピーを返す。
func (r *Run) Steps() []Step { return append([]Step(nil), r.steps...) }

// Version は、保存したときのバージョンを返す。
func (r *Run) Version() int { return r.version }

// ExpiresAt は、Run を削除する有効期限を返す。
func (r *Run) ExpiresAt() time.Time { return r.expiresAt }

// IsExpired は、now の時点で有効期限を過ぎたかを返す。
// 保存先は有効期限ちょうどに削除するとは限らないため、読み込むたびに検証する。
func (r *Run) IsExpired(now time.Time) bool {
	return !now.Before(r.expiresAt)
}

// NewTurn は、クライアントが最後に表示していたステップの番号 base と、その後に起きた出来事 event を検証し、Turn を生成する。
// Run を開始するときは、base を 0 にし、event を goal にする。
func (r *Run) NewTurn(base int, event Event) (Turn, error) {
	if len(r.steps) == 0 {
		if base != 0 || event.Type() != GoalEvent {
			return Turn{}, fmt.Errorf("first turn needs base 0 and goal: %w", ErrInvalidInput)
		}
		return Turn{base: 0, event: event, steps: 0}, nil
	}
	if !r.canBeBase(base) {
		return Turn{}, fmt.Errorf("base %d cannot be specified: %w", base, ErrInvalidInput)
	}
	action := r.steps[base-1].decision.Action
	if !action.allowsEvent(event.Type()) {
		return Turn{}, fmt.Errorf("%s after %s: %w", event.Type(), action.Type(), ErrInvalidInput)
	}
	if err := checkAnswer(action, event.Answer()); err != nil {
		return Turn{}, err
	}
	return Turn{base: base, event: event, steps: len(r.steps)}, nil
}

// canBeBase は、ステップの番号 base を、クライアントが最後に表示していたステップとして受け付けるかを返す。
// 受け付けるのは、表示されなかったステップを除いた最後のステップと、そのステップを判断したときに表示されていたステップのみである。
func (r *Run) canBeBase(base int) bool {
	last := r.lastVisible()
	if last == 0 {
		return false
	}
	return base == last || (base > 0 && base == r.steps[last-1].base)
}

// lastVisible は、表示されなかったステップを除いた、最後のステップの番号を返す。
func (r *Run) lastVisible() int {
	for i, s := range slices.Backward(r.steps) {
		if !s.hidden {
			return i + 1
		}
	}
	return 0
}

// NavigationInput は、turn と新しい画面 page について、Navigator に渡す NavigationInput を生成する。
func (r *Run) NavigationInput(turn Turn, page Page) NavigationInput {
	history := make([]HistoryItem, 0, len(r.steps))
	goal := ""
	for i, s := range r.steps {
		hidden := s.hidden || i+1 > turn.base
		step := s
		step.hidden = hidden
		history = append(history, step.historyItem(r.historyEvent(s.base, s.event)))
		if s.event.Type() == GoalEvent {
			goal = s.event.Goal()
		}
	}
	if turn.event.Type() == GoalEvent {
		goal = turn.event.Goal()
	}
	input := NavigationInput{Goal: goal, Event: r.historyEvent(turn.base, turn.event), Page: page, History: history}
	if turn.base > 0 && turn.base <= len(r.steps) {
		input.PreviousAction = r.steps[turn.base-1].decision.Action.Type()
	}
	return input
}

// historyEvent は、ステップの番号 base の表示の後に起きた出来事 e を、履歴に使う形に変換して返す。
func (r *Run) historyEvent(base int, e Event) HistoryEvent {
	h := HistoryEvent{Type: e.Type(), Succeeded: e.Succeeded(), Goal: e.Goal()}
	if e.Type() == Answered && base > 0 && base <= len(r.steps) {
		h.Answer = answerText(r.steps[base-1].decision.Action, e.Answer())
	}
	return h
}

// CheckStepLimit は、turn でステップをもう1つ追加できなければ、ErrLimitExceeded をラップしたエラーを返す。
func (r *Run) CheckStepLimit(turn Turn) error {
	if len(r.steps) >= MaxSteps {
		return fmt.Errorf("run has %d steps: %w", MaxSteps, ErrLimitExceeded)
	}
	if turn.event.Type() == GoalEvent {
		return nil
	}
	if n := r.currentGoalSteps(); n >= MaxGoalSteps {
		return fmt.Errorf("goal has %d steps: %w", n, ErrLimitExceeded)
	}
	return nil
}

// currentGoalSteps は、最後に目的を受け取ったステップから最後までの、ステップの数を返す。
func (r *Run) currentGoalSteps() int {
	for i, s := range slices.Backward(r.steps) {
		if s.event.Type() == GoalEvent {
			return len(r.steps) - i
		}
	}
	return len(r.steps)
}

// AddStep は、turn と新しい画面 page で判断した操作 decision をステップとして追加し、追加したステップの番号（1 から）を返す。
// turn.Base より後のステップは、表示されなかったステップにする。
func (r *Run) AddStep(turn Turn, page Page, decision Decision, now time.Time) (int, error) {
	if turn.steps != len(r.steps) || turn.base > len(r.steps) {
		return 0, fmt.Errorf("turn was made for another state of the run: %w", ErrInvalidInput)
	}
	if err := r.CheckStepLimit(turn); err != nil {
		return 0, err
	}
	if turn.base == 0 || r.steps[turn.base-1].decision.Action.Type() != Request {
		decision.PreviousDone = nil
	}
	step, err := newStep(turn.base, turn.event, page, decision)
	if err != nil {
		return 0, err
	}
	for i := turn.base; i < len(r.steps); i++ {
		r.steps[i].hidden = true
	}
	r.steps = append(r.steps, step)
	r.expiresAt = now.Add(Lifetime)
	return len(r.steps), nil
}
