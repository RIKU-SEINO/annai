package run

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// EventType は、前の応答の後に起きた出来事の種類を表す。
type EventType string

const (
	// Operated は、annai が operate を実行したことを表す。
	Operated EventType = "operated"
	// Cancelled は、利用者が「この操作を中止」を押したことを表す。
	Cancelled EventType = "cancelled"
	// Changed は、annai の操作以外で、組み立て直す条件に当てはまるページの変化を検知したことを表す。
	Changed EventType = "changed"
	// Completed は、利用者が「完了」を押したことを表す。
	Completed EventType = "completed"
	// Skipped は、利用者が「この操作をスキップ」か「この質問をスキップ」を押したことを表す。
	Skipped EventType = "skipped"
	// Answered は、利用者が質問に回答したことを表す。
	Answered EventType = "answered"
	// GoalEvent は、利用者が新しい目的を送ったことを表す。
	GoalEvent EventType = "goal"
)

// MaxGoalLength は、目的の文の文字数の上限を表す。
const MaxGoalLength = 500

// EventSpec は、NewEvent に渡す出来事の中身を表す。
type EventSpec struct {
	Type EventType
	// Succeeded は、operated のときのみ指定する。
	Succeeded *bool
	// Answer は、answered のときのみ指定する。
	Answer Answer
	// Goal は、goal のときのみ指定する。
	Goal string
}

// Event は、前の応答の後に起きた1つの出来事を表す。
type Event struct {
	typ       EventType
	succeeded bool
	answer    Answer
	goal      string
}

// NewEvent は、出来事の種類ごとのルールを検証して、spec の Event を生成する。
func NewEvent(spec EventSpec) (Event, error) {
	switch spec.Type {
	case Operated, Cancelled, Changed, Completed, Skipped, Answered, GoalEvent:
	default:
		return Event{}, fmt.Errorf("unknown event type: %w", ErrInvalidInput)
	}
	if (spec.Type == Operated) != (spec.Succeeded != nil) {
		return Event{}, fmt.Errorf("%s and succeeded do not match: %w", spec.Type, ErrInvalidInput)
	}
	if (spec.Type == Answered) == spec.Answer.IsZero() {
		return Event{}, fmt.Errorf("%s and answer do not match: %w", spec.Type, ErrInvalidInput)
	}
	if spec.Type == GoalEvent {
		if strings.TrimSpace(spec.Goal) == "" {
			return Event{}, fmt.Errorf("empty goal: %w", ErrInvalidInput)
		}
		if utf8.RuneCountInString(spec.Goal) > MaxGoalLength {
			return Event{}, fmt.Errorf("goal too long: %w", ErrInvalidInput)
		}
	} else if spec.Goal != "" {
		return Event{}, fmt.Errorf("%s with goal: %w", spec.Type, ErrInvalidInput)
	}
	e := Event{typ: spec.Type, answer: spec.Answer, goal: spec.Goal}
	if spec.Succeeded != nil {
		e.succeeded = *spec.Succeeded
	}
	return e, nil
}

// Type は、出来事の種類を返す。
func (e Event) Type() EventType { return e.typ }

// Succeeded は、operated で、操作に成功したかを返す。
func (e Event) Succeeded() bool { return e.succeeded }

// Answer は、answered の回答を返す。
func (e Event) Answer() Answer { return e.answer }

// Goal は、goal の目的の文を返す。
func (e Event) Goal() string { return e.goal }
