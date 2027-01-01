package run_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestNewOptionAnswer(t *testing.T) {
	// arrange
	tests := []struct {
		name  string
		index int
		want  error
	}{
		{"番号が0のとき、Answerを生成する", 0, nil},
		{"番号が負のとき、ErrInvalidInputを返す", -1, run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			a, err := run.NewOptionAnswer(tt.index)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got, ok := a.Option(); err == nil && (!ok || got != tt.index || a.IsZero()) {
				t.Fatalf("Option() = %d, %v", got, ok)
			}
		})
	}
}

func TestNewTextAnswer(t *testing.T) {
	// arrange
	tests := []struct {
		name string
		text string
		want error
	}{
		{"自由記述の文があるとき、Answerを生成する", "両方", nil},
		{"上限の文字数のとき、Answerを生成する", strings.Repeat("あ", run.MaxAnswerLength), nil},
		{"上限の文字数を超えるとき、ErrInvalidInputを返す", strings.Repeat("あ", run.MaxAnswerLength+1), run.ErrInvalidInput},
		{"空白だけのとき、ErrInvalidInputを返す", " ", run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			a, err := run.NewTextAnswer(tt.text)

			// assert
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if _, ok := a.Option(); err == nil && (ok || a.Text() != tt.text) {
				t.Fatalf("answer = %+v", a)
			}
		})
	}
}

func TestAnswer_IsZero(t *testing.T) {
	t.Run("ゼロ値のとき、回答がないと判定する", func(t *testing.T) {
		// act
		got := run.Answer{}.IsZero()

		// assert
		if !got {
			t.Fatal("IsZero() = false")
		}
	})
}

// mustOptionAnswer は、選択肢の番号 index を選んだ Answer を返す。
func mustOptionAnswer(t *testing.T, index int) run.Answer {
	t.Helper()
	a, err := run.NewOptionAnswer(index)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// mustTextAnswer は、自由記述の text の Answer を返す。
func mustTextAnswer(t *testing.T, text string) run.Answer {
	t.Helper()
	a, err := run.NewTextAnswer(text)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
