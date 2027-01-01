package run_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestNewEvent(t *testing.T) {
	// arrange
	succeeded := true
	answer := mustOptionAnswer(t, 0)
	tests := []struct {
		name string
		spec run.EventSpec
		want error
	}{
		{"operatedに成功したかがあるとき、Eventを生成する", run.EventSpec{Type: run.Operated, Succeeded: &succeeded}, nil},
		{"operatedに成功したかがないとき、ErrInvalidInputを返す", run.EventSpec{Type: run.Operated}, run.ErrInvalidInput},
		{"cancelledに値がないとき、Eventを生成する", run.EventSpec{Type: run.Cancelled}, nil},
		{"cancelledに成功したかがあるとき、ErrInvalidInputを返す", run.EventSpec{Type: run.Cancelled, Succeeded: &succeeded}, run.ErrInvalidInput},
		{"changedに値がないとき、Eventを生成する", run.EventSpec{Type: run.Changed}, nil},
		{"completedに値がないとき、Eventを生成する", run.EventSpec{Type: run.Completed}, nil},
		{"skippedに値がないとき、Eventを生成する", run.EventSpec{Type: run.Skipped}, nil},
		{"skippedに回答があるとき、ErrInvalidInputを返す", run.EventSpec{Type: run.Skipped, Answer: answer}, run.ErrInvalidInput},
		{"answeredに回答があるとき、Eventを生成する", run.EventSpec{Type: run.Answered, Answer: answer}, nil},
		{"answeredに回答がないとき、ErrInvalidInputを返す", run.EventSpec{Type: run.Answered}, run.ErrInvalidInput},
		{"goalに目的の文があるとき、Eventを生成する", run.EventSpec{Type: run.GoalEvent, Goal: "送付先を変えたい"}, nil},
		{"goalに目的の文がないとき、ErrInvalidInputを返す", run.EventSpec{Type: run.GoalEvent}, run.ErrInvalidInput},
		{"goalの目的の文が空白のみのとき、ErrInvalidInputを返す", run.EventSpec{Type: run.GoalEvent, Goal: " "}, run.ErrInvalidInput},
		{"goalの目的の文が上限の文字数のとき、Eventを生成する", run.EventSpec{Type: run.GoalEvent, Goal: strings.Repeat("あ", run.MaxGoalLength)}, nil},
		{"goalの目的の文が上限の文字数を超えるとき、ErrInvalidInputを返す", run.EventSpec{Type: run.GoalEvent, Goal: strings.Repeat("あ", run.MaxGoalLength+1)}, run.ErrInvalidInput},
		{"changedに目的の文があるとき、ErrInvalidInputを返す", run.EventSpec{Type: run.Changed, Goal: "送付先を変えたい"}, run.ErrInvalidInput},
		{"未知の種類のとき、ErrInvalidInputを返す", run.EventSpec{Type: run.EventType("closed")}, run.ErrInvalidInput},
		{"種類が空のとき、ErrInvalidInputを返す", run.EventSpec{}, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.NewEvent(tt.spec)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewEvent_values(t *testing.T) {
	// arrange
	tests := []struct {
		name      string
		succeeded bool
	}{
		{"operatedで成功したとき、成功したと返す", true},
		{"operatedで失敗したとき、失敗したと返す", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			e, err := run.NewEvent(run.EventSpec{Type: run.Operated, Succeeded: &tt.succeeded})

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if e.Type() != run.Operated || e.Succeeded() != tt.succeeded {
				t.Fatalf("Type() = %q, Succeeded() = %v", e.Type(), e.Succeeded())
			}
		})
	}

	t.Run("answeredを生成したとき、回答を返す", func(t *testing.T) {
		// arrange
		answer := mustTextAnswer(t, "両方")

		// act
		e, err := run.NewEvent(run.EventSpec{Type: run.Answered, Answer: answer})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if e.Answer() != answer {
			t.Fatalf("Answer() = %+v", e.Answer())
		}
	})

	t.Run("goalを生成したとき、目的の文を返す", func(t *testing.T) {
		// act
		e, err := run.NewEvent(run.EventSpec{Type: run.GoalEvent, Goal: "送付先を変えたい"})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if e.Goal() != "送付先を変えたい" {
			t.Fatalf("Goal() = %q", e.Goal())
		}
	})
}

// mustEvent は、値のない種類 typ の Event を返す。
func mustEvent(t *testing.T, typ run.EventType) run.Event {
	t.Helper()
	e, err := run.NewEvent(run.EventSpec{Type: typ})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// mustGoal は、目的の文が goal の、goal の Event を返す。
func mustGoal(t *testing.T, goal string) run.Event {
	t.Helper()
	e, err := run.NewEvent(run.EventSpec{Type: run.GoalEvent, Goal: goal})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// mustOperated は、成功したかが succeeded の、operated の Event を返す。
func mustOperated(t *testing.T, succeeded bool) run.Event {
	t.Helper()
	e, err := run.NewEvent(run.EventSpec{Type: run.Operated, Succeeded: &succeeded})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// mustAnswered は、回答が answer の、answered の Event を返す。
func mustAnswered(t *testing.T, answer run.Answer) run.Event {
	t.Helper()
	e, err := run.NewEvent(run.EventSpec{Type: run.Answered, Answer: answer})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
