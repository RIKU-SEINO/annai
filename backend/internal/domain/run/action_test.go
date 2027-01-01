package run_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestNewAction(t *testing.T) {
	// arrange
	target := 3
	options := func(n int) []run.Option {
		o := make([]run.Option, n)
		for i := range o {
			o[i] = run.Option{Label: "選択肢"}
		}
		return o
	}
	tests := []struct {
		name string
		spec run.ActionSpec
		want error
	}{
		{"clickに要素のインデックスがあるとき、Actionを生成する", run.ActionSpec{Type: run.Click, Target: &target, Label: "「住所の変更」を開く", Message: "説明"}, nil},
		{"inputに要素のインデックスと入力する内容があるとき、Actionを生成する", run.ActionSpec{Type: run.Input, Target: &target, Value: "山田", Label: "名前を入れる", Message: "説明"}, nil},
		{"requestに要素のインデックスがあるとき、Actionを生成する", run.ActionSpec{Type: run.Request, Target: &target, Message: "予約番号を入れてください"}, nil},
		{"requestに要素のインデックスがないとき、Actionを生成する", run.ActionSpec{Type: run.Request, Message: "届いた確認コードを入れてください"}, nil},
		{"requestに入力する内容があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Target: &target, Value: "山田", Message: "説明"}, run.ErrInvalidAction},
		{"requestに操作の短い文言があるとき、Actionを生成する", run.ActionSpec{Type: run.Request, Target: &target, Label: "住所を入力して変更する", Message: "説明"}, nil},
		{"requestに選択肢があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Message: "説明", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"requestの要素のインデックスが負のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Request, Target: new(-1), Message: "説明"}, run.ErrInvalidAction},
		{"askに選択肢がないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか"}, run.ErrInvalidAction},
		{"askの選択肢が下限の数より少ないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MinOptions - 1)}, run.ErrInvalidAction},
		{"askに下限の数の選択肢があるとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MinOptions)}, nil},
		{"askに上限の数の選択肢があるとき、Actionを生成する", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MaxOptions)}, nil},
		{"askの選択肢が上限の数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options(run.MaxOptions + 1)}, run.ErrInvalidAction},
		{"askの選択肢の文言が空のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: " "}}}, run.ErrInvalidAction},
		{"askの選択肢の文言が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: strings.Repeat("あ", run.MaxOptionLabelLength+1)}}}, run.ErrInvalidAction},
		{"askの選択肢の説明が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "A"}, {Label: "B", Description: strings.Repeat("あ", run.MaxOptionDescriptionLength+1)}}}, run.ErrInvalidAction},
		{"finishに選択肢があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: "説明", Options: options(1)}, run.ErrInvalidAction},
		{"askに要素のインデックスがあるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Target: &target, Message: "説明", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"finishに要素のインデックスがあるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Target: &target, Message: "説明"}, run.ErrInvalidAction},
		{"unableに要素のインデックスがあるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Unable, Target: &target, Message: "説明"}, run.ErrInvalidAction},
		{"unableに要素のインデックスがないとき、Actionを生成する", run.ActionSpec{Type: run.Unable, Message: "電話でだけ受け付けています"}, nil},
		{"clickに要素のインデックスがないとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Click, Message: "説明"}, run.ErrInvalidAction},
		{"backに要素のインデックスがあるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Back, Target: &target, Message: "説明"}, run.ErrInvalidAction},
		{"askに操作の短い文言があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Ask, Label: "ここ", Message: "説明", Options: options(run.MinOptions)}, run.ErrInvalidAction},
		{"clickに入力する内容があるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Click, Target: &target, Value: "山田", Message: "説明"}, run.ErrInvalidAction},
		{"説明が空白だけのとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: " "}, run.ErrInvalidAction},
		{"要素のインデックスが負のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Click, Target: new(-1), Message: "説明"}, run.ErrInvalidAction},
		{"説明が上限の文字数のとき、Actionを生成する", run.ActionSpec{Type: run.Finish, Message: strings.Repeat("あ", run.MaxMessageLength)}, nil},
		{"説明が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Finish, Message: strings.Repeat("あ", run.MaxMessageLength+1)}, run.ErrInvalidAction},
		{"文言が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Click, Target: &target, Label: strings.Repeat("あ", run.MaxLabelLength+1), Message: "説明"}, run.ErrInvalidAction},
		{"入力する内容が上限の文字数を超えるとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.Input, Target: &target, Value: strings.Repeat("あ", run.MaxValueLength+1), Message: "説明"}, run.ErrInvalidAction},
		{"未知の種類のとき、ErrInvalidActionを返す", run.ActionSpec{Type: run.ActionType("scroll"), Message: "説明"}, run.ErrInvalidAction},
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

func TestActionType_Ends(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		typ  run.ActionType
		want bool
	}{
		{"clickのとき、Runを終了しない", run.Click, false},
		{"inputのとき、Runを終了しない", run.Input, false},
		{"backのとき、Runを終了しない", run.Back, false},
		{"requestのとき、Runを終了しない", run.Request, false},
		{"askのとき、Runを終了しない", run.Ask, false},
		{"finishのとき、Runを終了する", run.Finish, true},
		{"unableのとき、Runを終了する", run.Unable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got := tt.typ.Ends()

			// assert
			if got != tt.want {
				t.Fatalf("Ends() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewAction_Options(t *testing.T) {
	t.Run("生成した後に元の選択肢を変更したとき、Actionの選択肢は変わらない", func(t *testing.T) {
		// arrange
		options := []run.Option{{Label: "契約者の住所"}, {Label: "請求書の送付先"}}
		a, err := run.NewAction(run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options})
		if err != nil {
			t.Fatal(err)
		}

		// act
		options[0].Label = "別"

		// assert
		if got := a.Options()[0].Label; got != "契約者の住所" {
			t.Fatalf("Label = %q", got)
		}
	})
}

func TestNewAction_Target(t *testing.T) {
	t.Run("生成した後に元の変数を変更したとき、Actionの要素のインデックスは変わらない", func(t *testing.T) {
		// arrange
		target := 3
		a, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Message: "説明"})
		if err != nil {
			t.Fatal(err)
		}

		// act
		target = 9

		// assert
		if got, _ := a.Target(); got != 3 {
			t.Fatalf("Target() = %d, want 3", got)
		}
	})
}

// mustDecision は、typ と target の操作を持つ Decision を返す。
func mustDecision(t *testing.T, typ run.ActionType, target *int, value string) run.Decision {
	t.Helper()
	label := ""
	if typ == run.Click || typ == run.Input {
		label = "ここ"
	}
	a, err := run.NewAction(run.ActionSpec{Type: typ, Target: target, Value: value, Label: label, Message: "説明"})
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
