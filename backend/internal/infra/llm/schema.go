package llm

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// AnswerSchema は、LLM の返答の JSON Schema を表す。
// schemas/ は api/ から生成してコピーしたファイルのため、手で編集しない。
//
//go:embed schemas/NavigatorAnswer.json
var AnswerSchema []byte

// navigatorAnswer は、LLM の返答を表す。
type navigatorAnswer struct {
	Type      string `json:"type"`
	Operation *struct {
		Kind   string  `json:"kind"`
		Target *int    `json:"target"`
		Value  *string `json:"value"`
	} `json:"operation"`
	Targets []int   `json:"targets"`
	Label   *string `json:"label"`
	Message string  `json:"message"`
	Options []struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	} `json:"options"`
	Outcome      *string `json:"outcome"`
	Reason       *string `json:"reason"`
	PreviousDone *bool   `json:"previous_done"`
	Confirm      *bool   `json:"confirm"`
	Note         string  `json:"note"`
}

// ParsedAnswer は、パースした LLM の返答を表す。
type ParsedAnswer struct {
	Action       run.Action
	PreviousDone *bool
	Note         string
}

// ParseAnswer は、LLM の返答のテキスト text から ParsedAnswer を生成する。
func ParseAnswer(text string) (ParsedAnswer, error) {
	var a navigatorAnswer
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return ParsedAnswer{}, NewAnswerError(AnswerUnreadable, run.ErrInvalidAction)
	}
	options := make([]run.Option, 0, len(a.Options))
	for _, o := range a.Options {
		options = append(options, run.Option{Label: o.Label, Description: o.Description})
	}
	spec := run.ActionSpec{
		Type: run.ActionType(a.Type), Targets: a.Targets, Label: deref(a.Label), Message: a.Message, Options: options,
		Outcome: run.Outcome(deref(a.Outcome)), Reason: run.Reason(deref(a.Reason)), Confirm: a.Confirm != nil && *a.Confirm,
	}
	if a.Operation != nil {
		spec.Operation = &run.OperationSpec{Kind: run.OperationKind(a.Operation.Kind), Target: a.Operation.Target, Value: deref(a.Operation.Value)}
	}
	action, err := run.NewAction(spec)
	if err != nil {
		return ParsedAnswer{}, NewAnswerError(AnswerBreaksRule, err)
	}
	if utf8.RuneCountInString(a.Note) > run.MaxNoteLength {
		return ParsedAnswer{}, NewAnswerError(AnswerBreaksRule, fmt.Errorf("note too long: %w", run.ErrInvalidAction))
	}
	return ParsedAnswer{Action: action, PreviousDone: a.PreviousDone, Note: a.Note}, nil
}

// deref は、s が指す文字列を返す。
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
