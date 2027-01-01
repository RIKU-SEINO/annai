package llm_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm"
)

func TestParseAnswer(t *testing.T) {
	t.Run("askに選択肢があるとき、選択肢を持つActionを返す", func(t *testing.T) {
		// arrange
		text := `{"type":"ask","target":null,"value":null,"label":null,"message":"どちらの住所ですか","options":[{"label":"契約者の住所","description":""},{"label":"請求書の送付先","description":"請求書だけを別の住所に送る"}]}`

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		a := got.Action
		options := a.Options()
		if a.Type() != run.Ask || len(options) != 2 || options[1] != (run.Option{Label: "請求書の送付先", Description: "請求書だけを別の住所に送る"}) {
			t.Fatalf("action = %+v, options = %+v", a, options)
		}
	})

	t.Run("unableのとき、選択肢のないActionを返す", func(t *testing.T) {
		// arrange
		text := `{"type":"unable","target":null,"value":null,"label":null,"message":"電話でだけ受け付けています","options":[],"note":""}`

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil || got.Action.Type() != run.Unable || len(got.Action.Options()) != 0 {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	t.Run("requestで要素のインデックスがないとき、targetのないActionを返す", func(t *testing.T) {
		// arrange
		text := `{"type":"request","target":null,"value":null,"label":null,"message":"届いた確認コードを入れてください","options":[],"note":""}`

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		_, hasTarget := got.Action.Target()
		if err != nil || got.Action.Type() != run.Request || hasTarget {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	t.Run("noteがあるとき、noteを返す", func(t *testing.T) {
		// arrange
		text := `{"type":"back","target":null,"value":null,"label":null,"message":"戻ります","options":[],"note":"プランAは月3000円"}`

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil || got.Note != "プランAは月3000円" {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	t.Run("noteが上限の文字数を超えるとき、ルールに合わない返答として扱う", func(t *testing.T) {
		// arrange
		note := strings.Repeat("あ", run.MaxNoteLength+1)
		text := `{"type":"back","target":null,"value":null,"label":null,"message":"戻ります","options":[],"note":"` + note + `"}`

		// act
		_, err := llm.ParseAnswer(text)

		// assert
		answerErr, ok := errors.AsType[*llm.AnswerError](err)
		if !ok || answerErr.Reason != llm.AnswerBreaksRule || !errors.Is(err, run.ErrInvalidAction) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("未知の種類のとき、ルールに合わない返答として扱う", func(t *testing.T) {
		// arrange
		text := `{"type":"explain","target":null,"value":null,"label":null,"message":"説明","options":[]}`

		// act
		_, err := llm.ParseAnswer(text)

		// assert
		answerErr, ok := errors.AsType[*llm.AnswerError](err)
		if !ok || answerErr.Reason != llm.AnswerBreaksRule || !errors.Is(err, run.ErrInvalidAction) {
			t.Fatalf("err = %v", err)
		}
	})
}

// generatedSchemaDir は、api/ で TypeSpec から生成したスキーマのディレクトリを表す。
const generatedSchemaDir = "../../../../api/generated/schemas"

// loadGeneratedSchema は、生成したスキーマ name を、copy-schemas.mjs と同じく $schema と $id を除き、$ref を中身に置き換えて返す。
func loadGeneratedSchema(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(generatedSchemaDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	delete(schema, "$schema")
	delete(schema, "$id")
	return schema
}

// normalize は、raw のキーを並べ替え、ほかのファイルへの $ref を中身に置き換えた JSON を返す。
func normalize(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		for i, c := range list {
			list[i] = normalize(t, c)
		}
		return mustMarshal(t, list)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return mustMarshal(t, raw)
	}
	var ref string
	if json.Unmarshal(obj["$ref"], &ref) == nil && strings.HasSuffix(ref, ".json") {
		delete(obj, "$ref")
		for k, v := range loadGeneratedSchema(t, ref) {
			if _, ok := obj[k]; !ok {
				obj[k] = v
			}
		}
	}
	for k, v := range obj {
		obj[k] = normalize(t, v)
	}
	return mustMarshal(t, obj)
}

// mustMarshal は、v を JSON にしたものを返す。
func mustMarshal[T map[string]json.RawMessage | []json.RawMessage | json.RawMessage](t *testing.T, v T) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAnswerSchema_apiで生成したスキーマと同じである(t *testing.T) {
	// arrange
	want := normalize(t, mustMarshal(t, loadGeneratedSchema(t, "NavigatorAnswer.json")))

	// act
	got := normalize(t, llm.AnswerSchema)

	// assert
	if string(got) != string(want) {
		t.Fatal("schemas/NavigatorAnswer.json が api/generated と違う。api/ で pnpm build を実行する")
	}
}
