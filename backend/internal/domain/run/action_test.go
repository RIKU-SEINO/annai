package run_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestNewOperation(t *testing.T) {
	// arrange
	target := 3
	tests := []struct {
		name string
		spec run.OperationSpec
		want error
	}{
		{"clickに要素のインデックスがあるとき、Operationを生成する", run.OperationSpec{Kind: run.Click, Target: &target}, nil},
		{"clickに要素のインデックスがないとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Click}, run.ErrInvalidAction},
		{"clickに入力する内容があるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Click, Target: &target, Value: "山田"}, run.ErrInvalidAction},
		{"inputに要素のインデックスと入力する内容があるとき、Operationを生成する", run.OperationSpec{Kind: run.Input, Target: &target, Value: "山田"}, nil},
		{"inputに要素のインデックスがないとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Input, Value: "山田"}, run.ErrInvalidAction},
		{"inputの入力する内容が上限の文字数のとき、Operationを生成する", run.OperationSpec{Kind: run.Input, Target: &target, Value: strings.Repeat("あ", run.MaxValueLength)}, nil},
		{"inputの入力する内容が上限の文字数を超えるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Input, Target: &target, Value: strings.Repeat("あ", run.MaxValueLength+1)}, run.ErrInvalidAction},
		{"backに要素のインデックスがないとき、Operationを生成する", run.OperationSpec{Kind: run.Back}, nil},
		{"backに要素のインデックスがあるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Back, Target: &target}, run.ErrInvalidAction},
		{"backに入力する内容があるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Back, Value: "山田"}, run.ErrInvalidAction},
		{"forwardに要素のインデックスがないとき、Operationを生成する", run.OperationSpec{Kind: run.Forward}, nil},
		{"forwardに要素のインデックスがあるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Forward, Target: &target}, run.ErrInvalidAction},
		{"要素のインデックスが0のとき、Operationを生成する", run.OperationSpec{Kind: run.Click, Target: new(0)}, nil},
		{"要素のインデックスが負のとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Click, Target: new(-1)}, run.ErrInvalidAction},
		{"要素のインデックスが32ビットの整数の上限のとき、Operationを生成する", run.OperationSpec{Kind: run.Click, Target: new(math.MaxInt32)}, nil},
		{"要素のインデックスが32ビットの整数の上限を超えるとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.Click, Target: new(math.MaxInt32 + 1)}, run.ErrInvalidAction},
		{"未知の種類のとき、ErrInvalidActionを返す", run.OperationSpec{Kind: run.OperationKind("scroll")}, run.ErrInvalidAction},
		{"種類が空のとき、ErrInvalidActionを返す", run.OperationSpec{}, run.ErrInvalidAction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.NewOperation(tt.spec)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewOperation_values(t *testing.T) {
	t.Run("inputを生成したとき、種類と要素のインデックスと入力する内容を返す", func(t *testing.T) {
		// arrange
		target := 3

		// act
		o, err := run.NewOperation(run.OperationSpec{Kind: run.Input, Target: &target, Value: "山田"})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := o.Target(); o.Kind() != run.Input || !ok || got != 3 || o.Value() != "山田" {
			t.Fatalf("Kind() = %q, Target() = %d, %v, Value() = %q", o.Kind(), got, ok, o.Value())
		}
	})

	t.Run("backを生成したとき、要素のインデックスがないと返す", func(t *testing.T) {
		// act
		o, err := run.NewOperation(run.OperationSpec{Kind: run.Back})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := o.Target(); ok {
			t.Fatal("Target() ok = true")
		}
	})

	t.Run("生成した後に元の変数を変更したとき、Operationの要素のインデックスは変わらない", func(t *testing.T) {
		// arrange
		target := 3
		o, err := run.NewOperation(run.OperationSpec{Kind: run.Click, Target: &target})
		if err != nil {
			t.Fatal(err)
		}

		// act
		target = 9

		// assert
		if got, _ := o.Target(); got != 3 {
			t.Fatalf("Target() = %d, want 3", got)
		}
	})
}

func TestNewAction(t *testing.T) {
	// arrange
	target := 3
	click := &run.OperationSpec{Kind: run.Click, Target: &target}
	options := func(n int) []run.Option {
		o := make([]run.Option, n)
		for i := range o {
			o[i] = run.Option{Label: "選択肢"}
		}
		return o
	}
	targets := func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = i
		}
		return s
	}
	tests := []struct {
		name string
		spec run.ActionSpec
		want error
	}{
		{"operateに操作と文言があるとき、Actionを生成する", run.ActionSpec{Type: run.Operate, Operation: click, Label: "「住所の変更」を開く", Message: "説明"}, nil},
		{"operateに操作がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Label: "ここ", Message: "説明"}, run.ErrInvalidAction},
		{"operateの操作がルールに合わないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click}, Label: "ここ", Message: "説明"}, run.ErrInvalidAction},
		{"operateに文言がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: click, Message: "説明"}, run.ErrInvalidAction},
		{"operateの文言が空白のみのとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: click, Label: " ", Message: "説明"}, run.ErrInvalidAction},
		{"operateに枠で囲む要素があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: click, Targets: []int{1}, Label: "ここ", Message: "説明"}, run.ErrInvalidAction},
		{"operateに選択肢があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: click, Label: "ここ", Message: "説明", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"operateに結果があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Operate, Operation: click, Label: "ここ", Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"operateに確認の指定があるとき、Actionを生成する", run.ActionSpec{Type: run.Operate, Operation: click, Confirm: true, Label: "「申し込む」を押す", Message: "説明"}, nil},
		{"requestに枠で囲む要素がないとき、Actionを生成する", run.ActionSpec{Type: run.Request, Message: "届いた確認コードを入れてください"}, nil},
		{"requestに上限の数の枠で囲む要素があるとき、Actionを生成する", run.ActionSpec{Type: run.Request, Targets: targets(run.MaxTargets), Message: "説明"}, nil},
		{"requestの枠で囲む要素が上限の数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Targets: targets(run.MaxTargets + 1), Message: "説明"}, run.ErrInvalidAction},
		{"requestの枠で囲む要素が重複するとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Targets: []int{1, 12, 1}, Message: "説明"}, run.ErrInvalidAction},
		{"requestの枠で囲む要素のインデックスが負のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Targets: []int{-1}, Message: "説明"}, run.ErrInvalidAction},
		{"requestに文言があるとき、Actionを生成する", run.ActionSpec{Type: run.Request, Targets: []int{1}, Label: "住所を入力して変更する", Message: "説明"}, nil},
		{"requestに操作があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Operation: click, Message: "説明"}, run.ErrInvalidAction},
		{"requestに選択肢があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Message: "説明", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"requestに結果があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"requestに確認の指定があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Confirm: true, Message: "説明"}, run.ErrInvalidAction},
		{"askに下限の数の選択肢があるとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MinOptions)}, nil},
		{"askに上限の数の選択肢があるとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MaxOptions)}, nil},
		{"askに選択肢がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか"}, run.ErrInvalidAction},
		{"askの選択肢が下限の数より少ないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MinOptions - 1)}, run.ErrInvalidAction},
		{"askの選択肢が上限の数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MaxOptions + 1)}, run.ErrInvalidAction},
		{"askの選択肢の文言が空白のみのとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: " "}}}, run.ErrInvalidAction},
		{"askの選択肢の文言が上限の文字数のとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: strings.Repeat("あ", run.MaxOptionLabelLength)}}}, nil},
		{"askの選択肢の文言が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: strings.Repeat("あ", run.MaxOptionLabelLength+1)}}}, run.ErrInvalidAction},
		{"askの選択肢の説明が上限の文字数のとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: "B", Description: strings.Repeat("あ", run.MaxOptionDescriptionLength)}}}, nil},
		{"askの選択肢の説明が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: "B", Description: strings.Repeat("あ", run.MaxOptionDescriptionLength+1)}}}, run.ErrInvalidAction},
		{"askに文言があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Label: "ここ", Message: "どちらですか", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"askに枠で囲む要素があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Targets: []int{1}, Message: "どちらですか", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"askに操作があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Operation: click, Message: "どちらですか", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"askに達成できなかった原因があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MinOptions), Reason: run.ReasonUnknown}, run.ErrInvalidAction},
		{"askに確認の指定があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Confirm: true, Message: "どちらですか", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"finishの結果がachievedで原因がないとき、Actionを生成する", run.ActionSpec{Type: run.Finish, Message: "変更しました", Outcome: run.Achieved}, nil},
		{"finishの結果がachievedで原因があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Achieved, Reason: run.ReasonNotFound}, run.ErrInvalidAction},
		{"finishの結果がpartially-achievedで原因があるとき、Actionを生成する", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.PartiallyAchieved, Reason: run.ReasonUnknown}, nil},
		{"finishの結果がpartially-achievedで原因がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.PartiallyAchieved}, run.ErrInvalidAction},
		{"finishの結果がunachievableで原因があるとき、Actionを生成する", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Unachievable, Reason: run.ReasonNotOffered}, nil},
		{"finishの結果がunachievableで原因がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Unachievable}, run.ErrInvalidAction},
		{"finishの原因が未知の値のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Unachievable, Reason: run.Reason("timeout")}, run.ErrInvalidAction},
		{"finishに結果がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明"}, run.ErrInvalidAction},
		{"finishの結果が未知の値のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Outcome("failed")}, run.ErrInvalidAction},
		{"finishに文言があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Label: "ここ", Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"finishに選択肢があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: run.Achieved, Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"finishに枠で囲む要素があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Targets: []int{1}, Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"finishに操作があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Operation: click, Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"finishに確認の指定があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Confirm: true, Message: "説明", Outcome: run.Achieved}, run.ErrInvalidAction},
		{"説明が空白のみのとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Message: " "}, run.ErrInvalidAction},
		{"説明が上限の文字数のとき、Actionを生成する", run.ActionSpec{Type: run.Request, Message: strings.Repeat("あ", run.MaxMessageLength)}, nil},
		{"説明が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Message: strings.Repeat("あ", run.MaxMessageLength+1)}, run.ErrInvalidAction},
		{"文言が上限の文字数のとき、Actionを生成する", run.ActionSpec{Type: run.Request, Label: strings.Repeat("あ", run.MaxLabelLength), Message: "説明"}, nil},
		{"文言が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Label: strings.Repeat("あ", run.MaxLabelLength+1), Message: "説明"}, run.ErrInvalidAction},
		{"未知の種類のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.ActionType("click"), Message: "説明"}, run.ErrInvalidAction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.NewAction(tt.spec)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewAction_reasons(t *testing.T) {
	// arrange
	reasons := []run.Reason{
		run.ReasonNotOffered, run.ReasonNotEligible, run.ReasonNotFound, run.ReasonUnclearGoal,
		run.ReasonUnrelatedGoal, run.ReasonProhibited, run.ReasonUnknown,
	}
	for _, outcome := range []run.Outcome{run.PartiallyAchieved, run.Unachievable} {
		for _, reason := range reasons {
			t.Run(string(outcome)+"の原因が"+string(reason)+"のとき、結果と原因を保持したActionを生成する", func(t *testing.T) {
				// act
				a, err := run.NewAction(run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: outcome, Reason: reason})

				// assert
				if err != nil {
					t.Fatal(err)
				}
				if a.Outcome() != outcome || a.Reason() != reason {
					t.Fatalf("Outcome() = %q, Reason() = %q", a.Outcome(), a.Reason())
				}
			})
		}
	}
}

func TestAction_Operation(t *testing.T) {
	t.Run("operateのとき、実行する操作を返す", func(t *testing.T) {
		// arrange
		target := 3
		a, err := run.NewAction(run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Input, Target: &target, Value: "山田"}, Label: "名前を入れる", Message: "説明"})
		if err != nil {
			t.Fatal(err)
		}

		// act
		op, ok := a.Operation()

		// assert
		if got, _ := op.Target(); !ok || op.Kind() != run.Input || got != 3 || op.Value() != "山田" {
			t.Fatalf("Operation() = %+v, %v", op, ok)
		}
	})

	t.Run("operate以外のとき、操作がないと返す", func(t *testing.T) {
		// arrange
		a := mustRequest(t).Action

		// act
		_, ok := a.Operation()

		// assert
		if ok {
			t.Fatal("Operation() ok = true")
		}
	})
}

func TestAction_Confirm(t *testing.T) {
	// arrange
	target := 3
	tests := []struct {
		name    string
		confirm bool
	}{
		{"確認を指定したoperateのとき、trueを返す", true},
		{"確認を指定していないoperateのとき、falseを返す", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := run.NewAction(run.ActionSpec{
				Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &target}, Confirm: tt.confirm, Label: "「申し込む」を押す", Message: "説明",
			})
			if err != nil {
				t.Fatal(err)
			}

			// act
			got := a.Confirm()

			// assert
			if got != tt.confirm {
				t.Fatalf("Confirm() = %v, want %v", got, tt.confirm)
			}
		})
	}
}

func TestNewAction_copies(t *testing.T) {
	t.Run("生成した後に元の選択肢を変更したとき、Actionの選択肢は変わらない", func(t *testing.T) {
		// arrange
		options := []run.Option{{Label: "契約者の住所"}, {Label: "請求書の送付先"}}
		a, err := run.NewAction(run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options})
		if err != nil {
			t.Fatal(err)
		}

		// act
		options[0].Label = "別"
		a.Options()[1].Label = "別"

		// assert
		if got := a.Options(); got[0].Label != "契約者の住所" || got[1].Label != "請求書の送付先" {
			t.Fatalf("Options() = %+v", got)
		}
	})

	t.Run("生成した後に元の枠で囲む要素を変更したとき、Actionの枠で囲む要素は変わらない", func(t *testing.T) {
		// arrange
		targets := []int{1, 12}
		a, err := run.NewAction(run.ActionSpec{Type: run.Request, Targets: targets, Message: "説明"})
		if err != nil {
			t.Fatal(err)
		}

		// act
		targets[0] = 5
		a.Targets()[1] = 5

		// assert
		if got := a.Targets(); !slices.Equal(got, []int{1, 12}) {
			t.Fatalf("Targets() = %v", got)
		}
	})
}

// mustOperate は、種類 kind、要素のインデックス target、入力する内容 value の操作を実行する operate の Decision を返す。
func mustOperate(t *testing.T, kind run.OperationKind, target *int, value string) run.Decision {
	t.Helper()
	a, err := run.NewAction(run.ActionSpec{
		Type: run.Operate, Operation: &run.OperationSpec{Kind: kind, Target: target, Value: value}, Label: "ここ", Message: "説明",
	})
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a}
}

// mustRequest は、要素のインデックス targets を枠で囲む request の Decision を返す。
func mustRequest(t *testing.T, targets ...int) run.Decision {
	t.Helper()
	a, err := run.NewAction(run.ActionSpec{Type: run.Request, Targets: targets, Label: "住所を入力する", Message: "新しい住所を入れてください"})
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a}
}

// mustAsk は、選択肢 labels を持つ ask の Decision を返す。
func mustAsk(t *testing.T, labels ...string) run.Decision {
	t.Helper()
	options := make([]run.Option, 0, len(labels))
	for _, l := range labels {
		options = append(options, run.Option{Label: l})
	}
	a, err := run.NewAction(run.ActionSpec{Type: run.Ask, Message: "どちらの住所ですか", Options: options})
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a}
}

// mustFinish は、結果 outcome と原因 reason を伝える finish の Decision を返す。
func mustFinish(t *testing.T, outcome run.Outcome, reason run.Reason) run.Decision {
	t.Helper()
	a, err := run.NewAction(run.ActionSpec{Type: run.Finish, Message: "説明", Outcome: outcome, Reason: reason})
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a}
}
