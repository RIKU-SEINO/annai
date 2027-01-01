package run

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// ActionType は、操作の種類を表す。
type ActionType string

const (
	// Operate は、元に戻せる操作を、annai が利用者の承認なしに実行することを表す。
	Operate ActionType = "operate"
	// Request は、annai が自動で操作すべきでない操作を、利用者に依頼することを表す。
	Request ActionType = "request"
	// Ask は、利用者に質問することを表す。
	Ask ActionType = "ask"
	// Finish は、目的について結果を伝え、次の目的を待つことを表す。
	Finish ActionType = "finish"
)

// OperationKind は、annai がページに対して実行する操作の種類を表す。
type OperationKind string

const (
	// Click は、要素をクリックする操作を表す。
	Click OperationKind = "click"
	// Input は、要素の値を value にする操作を表す。
	Input OperationKind = "input"
	// Back は、ブラウザの履歴で前のページに戻る操作を表す。
	Back OperationKind = "back"
	// Forward は、ブラウザの履歴で次のページに進む操作を表す。
	Forward OperationKind = "forward"
)

// Outcome は、finish で伝える結果を表す。
type Outcome string

const (
	// Achieved は、目的を達成したことを表す。
	Achieved Outcome = "achieved"
	// PartiallyAchieved は、目的の一部のみを達成したことを表す。
	PartiallyAchieved Outcome = "partially-achieved"
	// Unachievable は、目的を達成できないことを表す。原因は Reason で表す。
	Unachievable Outcome = "unachievable"
)

// Reason は、目的の全体か一部を達成できなかった原因を表す。
// 定数には Reason を前に付ける。NotFound が ErrNotFound と、Unknown がほかの種類の値と紛れないようにするためである。
type Reason string

const (
	// ReasonNotOffered は、サイトが、その手続きを受け付けていないことを表す。
	ReasonNotOffered Reason = "not-offered"
	// ReasonNotEligible は、条件により、利用者はその手続きができないことを表す。
	ReasonNotEligible Reason = "not-eligible"
	// ReasonNotFound は、探索しても、目的のページが見つからないことを表す。
	ReasonNotFound Reason = "not-found"
	// ReasonUnclearGoal は、目的の文から、何をすればよいかを決められないことを表す。
	ReasonUnclearGoal Reason = "unclear-goal"
	// ReasonUnrelatedGoal は、目的が、開いているサイトと関係がないことを表す。
	ReasonUnrelatedGoal Reason = "unrelated-goal"
	// ReasonProhibited は、目的が、不正や規約の違反に該当することを表す。
	ReasonProhibited Reason = "prohibited"
	// ReasonUnknown は、原因を1つに決められないことを表す。
	ReasonUnknown Reason = "unknown"
)

// maxTarget は、API の要素のインデックスに使える32ビットの整数の上限を表す。
const maxTarget = math.MaxInt32

const (
	// MaxMessageLength は、説明の文字数の上限を表す。
	MaxMessageLength = 1000
	// MaxLabelLength は、操作の短い文言の文字数の上限を表す。
	MaxLabelLength = 100
	// MaxValueLength は、入力する内容の文字数の上限を表す。
	MaxValueLength = 500
	// MaxTargets は、request で枠で囲む要素の数の上限を表す。
	MaxTargets = 20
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

// OperationSpec は、NewOperation に渡す操作の中身を表す。
type OperationSpec struct {
	Kind   OperationKind
	Target *int
	Value  string
}

// Operation は、annai がページに対して実行する1つの操作を表す。
type Operation struct {
	kind      OperationKind
	target    int
	hasTarget bool
	value     string
}

// NewOperation は、操作の種類ごとのルールを検証して、spec の Operation を生成する。
func NewOperation(spec OperationSpec) (Operation, error) {
	switch spec.Kind {
	case Click, Input:
		if spec.Target == nil {
			return Operation{}, fmt.Errorf("%s without target: %w", spec.Kind, ErrInvalidAction)
		}
	case Back, Forward:
		if spec.Target != nil {
			return Operation{}, fmt.Errorf("%s with target: %w", spec.Kind, ErrInvalidAction)
		}
	default:
		return Operation{}, fmt.Errorf("unknown operation kind: %w", ErrInvalidAction)
	}
	if spec.Kind != Input && spec.Value != "" {
		return Operation{}, fmt.Errorf("%s with value: %w", spec.Kind, ErrInvalidAction)
	}
	if utf8.RuneCountInString(spec.Value) > MaxValueLength {
		return Operation{}, fmt.Errorf("value too long: %w", ErrInvalidAction)
	}
	o := Operation{kind: spec.Kind, value: spec.Value}
	if spec.Target != nil {
		if err := checkTarget(*spec.Target); err != nil {
			return Operation{}, err
		}
		o.target, o.hasTarget = *spec.Target, true
	}
	return o, nil
}

// Kind は、操作の種類を返す。
func (o Operation) Kind() OperationKind { return o.kind }

// Target は、操作する要素のインデックスを返す。
func (o Operation) Target() (target int, ok bool) { return o.target, o.hasTarget }

// Value は、入力する内容を返す。
func (o Operation) Value() string { return o.value }

// ActionSpec は、NewAction に渡す操作の中身を表す。
type ActionSpec struct {
	Type ActionType
	// Operation は、operate のときのみ指定する。
	Operation *OperationSpec
	// Confirm は、operate のときのみ指定する。
	Confirm bool
	// Targets は、request で枠で囲む要素のインデックスを表す。
	Targets []int
	Label   string
	Message string
	Options []Option
	// Outcome は、finish のときのみ指定する。
	Outcome Outcome
	// Reason は、Outcome が PartiallyAchieved か Unachievable のときのみ指定する。
	Reason Reason
}

// Action は、次の1つの操作を表す。
type Action struct {
	typ       ActionType
	operation Operation
	confirm   bool
	targets   []int
	label     string
	message   string
	options   []Option
	outcome   Outcome
	reason    Reason
}

// NewAction は、操作の種類ごとのルールを検証して、spec の Action を生成する。
func NewAction(spec ActionSpec) (Action, error) {
	if err := checkShape(spec); err != nil {
		return Action{}, err
	}
	a := Action{
		typ: spec.Type, confirm: spec.Confirm, label: spec.Label, message: spec.Message, outcome: spec.Outcome, reason: spec.Reason,
	}
	if spec.Operation != nil {
		op, err := NewOperation(*spec.Operation)
		if err != nil {
			return Action{}, err
		}
		a.operation = op
	}
	if err := checkTargets(spec.Targets); err != nil {
		return Action{}, err
	}
	if strings.TrimSpace(spec.Message) == "" {
		return Action{}, fmt.Errorf("empty message: %w", ErrInvalidAction)
	}
	if err := checkTextLengths(spec.Label, spec.Message); err != nil {
		return Action{}, err
	}
	if err := checkOptions(spec.Type, spec.Options); err != nil {
		return Action{}, err
	}
	a.targets = append([]int(nil), spec.Targets...)
	a.options = append([]Option(nil), spec.Options...)
	return a, nil
}

// checkShape は、spec に、操作の種類 spec.Type で使わない値があるか、必要な値がなければ、エラーを返す。
func checkShape(spec ActionSpec) error {
	switch spec.Type {
	case Operate, Request, Ask, Finish:
	default:
		return fmt.Errorf("unknown action type: %w", ErrInvalidAction)
	}
	typ := spec.Type
	if (typ == Operate) != (spec.Operation != nil) {
		return fmt.Errorf("%s and operation do not match: %w", typ, ErrInvalidAction)
	}
	if typ != Operate && spec.Confirm {
		return fmt.Errorf("%s with confirm: %w", typ, ErrInvalidAction)
	}
	if typ != Request && len(spec.Targets) > 0 {
		return fmt.Errorf("%s with targets: %w", typ, ErrInvalidAction)
	}
	if typ == Operate && strings.TrimSpace(spec.Label) == "" {
		return fmt.Errorf("operate without label: %w", ErrInvalidAction)
	}
	if (typ == Ask || typ == Finish) && spec.Label != "" {
		return fmt.Errorf("%s with label: %w", typ, ErrInvalidAction)
	}
	if typ != Finish && spec.Outcome != "" {
		return fmt.Errorf("%s with outcome: %w", typ, ErrInvalidAction)
	}
	if typ == Finish {
		switch spec.Outcome {
		case Achieved, PartiallyAchieved, Unachievable:
		default:
			return fmt.Errorf("finish with unknown outcome: %w", ErrInvalidAction)
		}
	}
	return checkReason(spec.Outcome, spec.Reason)
}

// checkReason は、達成できなかった原因 reason が、結果 outcome のルールに合わなければ、エラーを返す。
func checkReason(outcome Outcome, reason Reason) error {
	if outcome != PartiallyAchieved && outcome != Unachievable {
		if reason != "" {
			return fmt.Errorf("%q with reason: %w", outcome, ErrInvalidAction)
		}
		return nil
	}
	switch reason {
	case ReasonNotOffered, ReasonNotEligible, ReasonNotFound, ReasonUnclearGoal, ReasonUnrelatedGoal, ReasonProhibited, ReasonUnknown:
		return nil
	default:
		return fmt.Errorf("%q with unknown reason: %w", outcome, ErrInvalidAction)
	}
}

// checkTarget は、要素のインデックス target が API で扱える範囲になければ、エラーを返す。
func checkTarget(target int) error {
	if target < 0 || target > maxTarget {
		return fmt.Errorf("target out of range: %w", ErrInvalidAction)
	}
	return nil
}

// checkTargets は、request で枠で囲む要素のインデックス targets がルールに合わなければ、エラーを返す。
func checkTargets(targets []int) error {
	if len(targets) > MaxTargets {
		return fmt.Errorf("%d targets: %w", len(targets), ErrInvalidAction)
	}
	for i, t := range targets {
		if err := checkTarget(t); err != nil {
			return err
		}
		if slices.Contains(targets[:i], t) {
			return fmt.Errorf("duplicate target %d: %w", t, ErrInvalidAction)
		}
	}
	return nil
}

// checkTextLengths は、文言か説明が上限を超えていれば、エラーを返す。
func checkTextLengths(label, message string) error {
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

// Operation は、operate で実行する操作を返す。
func (a Action) Operation() (op Operation, ok bool) { return a.operation, a.typ == Operate }

// Confirm は、operate を実行する前に利用者に確認するかを返す。
func (a Action) Confirm() bool { return a.confirm }

// Targets は、request で枠で囲む要素のインデックスのコピーを返す。
func (a Action) Targets() []int { return append([]int(nil), a.targets...) }

// Label は、操作の短い文言を返す。
func (a Action) Label() string { return a.label }

// Message は、パネルに表示する説明を返す。
func (a Action) Message() string { return a.message }

// Options は、質問の選択肢のコピーを返す。
func (a Action) Options() []Option { return append([]Option(nil), a.options...) }

// Outcome は、finish で伝える結果を返す。
func (a Action) Outcome() Outcome { return a.outcome }

// Reason は、目的の全体か一部を達成できなかった原因を返す。
func (a Action) Reason() Reason { return a.reason }

// pageTargets は、操作が参照する、画面の要素のインデックスを返す。
func (a Action) pageTargets() []int {
	if t, ok := a.operation.Target(); ok && a.typ == Operate {
		return []int{t}
	}
	return a.Targets()
}

// allowsEvent は、この操作を表示した後に、出来事の種類 t を受け付けるかを返す。
func (a Action) allowsEvent(t EventType) bool {
	if t == GoalEvent {
		return true
	}
	switch a.typ {
	case Operate:
		return t == Operated || t == Cancelled || t == Changed
	case Request:
		return t == Changed || t == Completed || t == Skipped
	case Ask:
		return t == Answered || t == Skipped || t == Changed
	default:
		return false
	}
}
