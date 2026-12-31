package run

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// ActionType は、操作の種類を表す。
type ActionType string

const (
	// Click は、要素を押す操作を表す。
	Click ActionType = "click"
	// Input は、要素の値を value にする操作を表す。
	Input ActionType = "input"
	// Back は、前の画面に戻る操作を表す。
	Back ActionType = "back"
	// Request は、利用者に操作を頼む操作を表す。
	// 代行のときも、annai は操作しない。
	Request ActionType = "request"
	// Ask は、利用者に質問する操作を表す。
	Ask ActionType = "ask"
	// Finish は、目的を果たしたことを伝える操作を表す。
	Finish ActionType = "finish"
	// Unable は、このサイトでは目的を果たせないことを伝える操作を表す。
	Unable ActionType = "unable"
)

// Ends は、t の操作で Run が終わるかを返す。
func (t ActionType) Ends() bool {
	return t == Finish || t == Unable
}

// maxTarget は、API の番号に使える32ビットの整数の上限を表す。
const maxTarget = math.MaxInt32

const (
	// MaxMessageLength は、説明の文字数の上限を表す。
	MaxMessageLength = 1000
	// MaxLabelLength は、押す場所の横に出す文言の文字数の上限を表す。
	MaxLabelLength = 100
	// MaxValueLength は、入力する内容の文字数の上限を表す。
	MaxValueLength = 500
	// MinOptions は、質問の選択肢の数の下限を表す。
	MinOptions = 2
	// MaxOptions は、質問の選択肢の数の上限を表す。
	MaxOptions = 4
	// MaxOptionLabelLength は、選択肢の文言の文字数の上限を表す。
	MaxOptionLabelLength = 100
	// MaxOptionDescriptionLength は、選択肢の説明の文字数の上限を表す。
	MaxOptionDescriptionLength = 200
)

// Option は、質問の選択肢の1つを表す。
type Option struct {
	Label       string
	Description string
}

// ActionSpec は、NewAction に渡す操作の中身を表す。
type ActionSpec struct {
	Type    ActionType
	Target  *int
	Value   string
	Label   string
	Message string
	Options []Option
}

// Action は、次の1操作を表す。
type Action struct {
	typ       ActionType
	target    int
	hasTarget bool
	value     string
	label     string
	message   string
	options   []Option
}

// NewAction は、操作の種類ごとのルールを検証して、spec の Action を生成する。
func NewAction(spec ActionSpec) (Action, error) {
	typ, target, value, label, message := spec.Type, spec.Target, spec.Value, spec.Label, spec.Message
	switch typ {
	case Click, Input:
		if target == nil {
			return Action{}, fmt.Errorf("%s without target: %w", typ, ErrInvalidAction)
		}
	case Request:
		if label != "" {
			return Action{}, fmt.Errorf("%s with label: %w", typ, ErrInvalidAction)
		}
	case Back, Ask, Finish, Unable:
		if target != nil {
			return Action{}, fmt.Errorf("%s with target: %w", typ, ErrInvalidAction)
		}
		if label != "" {
			return Action{}, fmt.Errorf("%s with label: %w", typ, ErrInvalidAction)
		}
	default:
		return Action{}, fmt.Errorf("unknown action type: %w", ErrInvalidAction)
	}
	if target != nil && (*target < 0 || *target > maxTarget) {
		return Action{}, fmt.Errorf("target out of range: %w", ErrInvalidAction)
	}
	if typ != Input && value != "" {
		return Action{}, fmt.Errorf("%s with value: %w", typ, ErrInvalidAction)
	}
	if strings.TrimSpace(message) == "" {
		return Action{}, fmt.Errorf("empty message: %w", ErrInvalidAction)
	}
	if err := checkTextLengths(value, label, message); err != nil {
		return Action{}, err
	}
	if err := checkOptions(typ, spec.Options); err != nil {
		return Action{}, err
	}
	a := Action{typ: typ, value: value, label: label, message: message, options: append([]Option(nil), spec.Options...)}
	if target != nil {
		a.target, a.hasTarget = *target, true
	}
	return a, nil
}

// checkTextLengths は、入力する内容、文言、説明のどれかが上限を超えていれば、エラーを返す。
func checkTextLengths(value, label, message string) error {
	if utf8.RuneCountInString(value) > MaxValueLength {
		return fmt.Errorf("value too long: %w", ErrInvalidAction)
	}
	if utf8.RuneCountInString(label) > MaxLabelLength {
		return fmt.Errorf("label too long: %w", ErrInvalidAction)
	}
	if utf8.RuneCountInString(message) > MaxMessageLength {
		return fmt.Errorf("message too long: %w", ErrInvalidAction)
	}
	return nil
}

// checkOptions は、選択肢 options が操作の種類 typ のルールに合わなければ、エラーを返す。
func checkOptions(typ ActionType, options []Option) error {
	if typ != Ask {
		if len(options) > 0 {
			return fmt.Errorf("%s with options: %w", typ, ErrInvalidAction)
		}
		return nil
	}
	if len(options) < MinOptions || len(options) > MaxOptions {
		return fmt.Errorf("ask with %d options: %w", len(options), ErrInvalidAction)
	}
	for _, o := range options {
		if strings.TrimSpace(o.Label) == "" {
			return fmt.Errorf("empty option label: %w", ErrInvalidAction)
		}
		if utf8.RuneCountInString(o.Label) > MaxOptionLabelLength {
			return fmt.Errorf("option label too long: %w", ErrInvalidAction)
		}
		if utf8.RuneCountInString(o.Description) > MaxOptionDescriptionLength {
			return fmt.Errorf("option description too long: %w", ErrInvalidAction)
		}
	}
	return nil
}

// Type は、操作の種類を返す。
func (a Action) Type() ActionType { return a.typ }

// Target は、操作する要素の番号を返す。
func (a Action) Target() (target int, ok bool) {
	return a.target, a.hasTarget
}

// Value は、入力する内容を返す。
func (a Action) Value() string { return a.value }

// Label は、押す場所の横に出す文言を返す。
func (a Action) Label() string { return a.label }

// Message は、パネルに出す説明を返す。
func (a Action) Message() string { return a.message }

// Options は、質問の選択肢の写しを返す。
func (a Action) Options() []Option { return append([]Option(nil), a.options...) }
