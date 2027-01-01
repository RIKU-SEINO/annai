package llm_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/llm"
)

// answerJSON は、LLM の返答の JSON を、fields で上書きして返す。
// 上書きしないフィールドには、スキーマで「使わない」ことを表す値（null、空の配列、空の文字列）を入れる。
func answerJSON(t *testing.T, fields map[string]any) string {
	t.Helper()
	a := map[string]any{
		"type": "request", "operation": nil, "confirm": nil, "targets": []int{}, "label": nil, "message": "説明", "options": []any{},
		"outcome": nil, "reason": nil, "previous_done": nil, "note": "",
	}
	maps.Copy(a, fields)
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseAnswer(t *testing.T) {
	t.Run("operateでclickのとき、要素のインデックスを持つ操作のActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{
			"type": "operate", "operation": map[string]any{"kind": "click", "target": 3, "value": nil}, "label": "ここを押す",
		})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		op, ok := got.Action.Operation()
		if target, hasTarget := op.Target(); !ok || got.Action.Type() != run.Operate || op.Kind() != run.Click || !hasTarget || target != 3 || got.Action.Label() != "ここを押す" {
			t.Fatalf("action = %+v", got.Action)
		}
	})

	t.Run("operateでinputのとき、入力する内容を持つ操作のActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{
			"type": "operate", "operation": map[string]any{"kind": "input", "target": 5, "value": "1000001"}, "label": "郵便番号を入れる",
		})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if op, _ := got.Action.Operation(); op.Kind() != run.Input || op.Value() != "1000001" {
			t.Fatalf("operation = %+v", op)
		}
	})

	t.Run("operateでbackのとき、要素のインデックスのない操作のActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{
			"type": "operate", "operation": map[string]any{"kind": "back", "target": nil, "value": nil}, "label": "戻る",
		})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		op, _ := got.Action.Operation()
		if _, hasTarget := op.Target(); op.Kind() != run.Back || hasTarget {
			t.Fatalf("operation = %+v", op)
		}
	})

	// arrange
	confirmTests := []struct {
		name    string
		confirm any
		want    bool
	}{
		{"operateのconfirmがtrueのとき、確認してから実行するActionを返す", true, true},
		{"operateのconfirmがfalseのとき、確認せずに実行するActionを返す", false, false},
		{"operateのconfirmがnullのとき、確認せずに実行するActionを返す", nil, false},
	}
	for _, tt := range confirmTests {
		t.Run(tt.name, func(t *testing.T) {
			text := answerJSON(t, map[string]any{
				"type": "operate", "operation": map[string]any{"kind": "click", "target": 3, "value": nil}, "confirm": tt.confirm, "label": "「申し込む」を押す",
			})

			// act
			got, err := llm.ParseAnswer(text)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Action.Confirm() != tt.want {
				t.Fatalf("Confirm() = %v, want %v", got.Action.Confirm(), tt.want)
			}
		})
	}

	t.Run("requestに枠で囲む要素があるとき、そのインデックスを持つActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{"type": "request", "targets": []int{3, 7}, "label": "ログインする", "message": "ログインしてください"})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil || got.Action.Type() != run.Request || !slices.Equal(got.Action.Targets(), []int{3, 7}) {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	t.Run("askに選択肢があるとき、選択肢を持つActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{
			"type": "ask", "message": "どちらの住所ですか",
			"options": []map[string]string{{"label": "契約者の住所", "description": ""}, {"label": "請求書の送付先", "description": "請求書だけを別の住所に送る"}},
		})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		options := got.Action.Options()
		if got.Action.Type() != run.Ask || len(options) != 2 || options[1] != (run.Option{Label: "請求書の送付先", Description: "請求書だけを別の住所に送る"}) {
			t.Fatalf("action = %+v, options = %+v", got.Action, options)
		}
	})

	t.Run("finishで達成できなかった原因があるとき、結果と原因を持つActionを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{"type": "finish", "outcome": "unachievable", "reason": "not-offered", "message": "電話でのみ受け付けています"})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil || got.Action.Type() != run.Finish || got.Action.Outcome() != run.Unachievable || got.Action.Reason() != run.ReasonNotOffered {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	// arrange
	doneTests := []struct {
		name string
		done any
		want *bool
	}{
		{"previous_doneがtrueのとき、trueを返す", true, new(true)},
		{"previous_doneがfalseのとき、falseを返す", false, new(false)},
		{"previous_doneがnullのとき、nilを返す", nil, nil},
	}
	for _, tt := range doneTests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got, err := llm.ParseAnswer(answerJSON(t, map[string]any{"previous_done": tt.done}))

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if (got.PreviousDone == nil) != (tt.want == nil) || (got.PreviousDone != nil && *got.PreviousDone != *tt.want) {
				t.Fatalf("PreviousDone = %v, want %v", got.PreviousDone, tt.want)
			}
		})
	}

	t.Run("noteがあるとき、noteを返す", func(t *testing.T) {
		// arrange
		text := answerJSON(t, map[string]any{"note": "プランAは月3000円"})

		// act
		got, err := llm.ParseAnswer(text)

		// assert
		if err != nil || got.Note != "プランAは月3000円" {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	// arrange
	breakTests := []struct {
		name   string
		fields map[string]any
	}{
		{"noteが上限の文字数を超えるとき、ルールに合わない返答として扱う", map[string]any{"note": strings.Repeat("あ", run.MaxNoteLength+1)}},
		{"未知の種類のとき、ルールに合わない返答として扱う", map[string]any{"type": "explain"}},
		{"operateに操作がないとき、ルールに合わない返答として扱う", map[string]any{"type": "operate", "label": "押す"}},
		{"clickに要素のインデックスがないとき、ルールに合わない返答として扱う", map[string]any{
			"type": "operate", "operation": map[string]any{"kind": "click", "target": nil, "value": nil}, "label": "押す",
		}},
		{"operate以外の種類に操作があるとき、ルールに合わない返答として扱う", map[string]any{
			"operation": map[string]any{"kind": "back", "target": nil, "value": nil},
		}},
		{"request以外の種類に枠で囲む要素があるとき、ルールに合わない返答として扱う", map[string]any{
			"type": "operate", "operation": map[string]any{"kind": "back", "target": nil, "value": nil}, "label": "戻る", "targets": []int{3},
		}},
		{"operate以外の種類のconfirmがtrueのとき、ルールに合わない返答として扱う", map[string]any{"type": "request", "confirm": true}},
		{"finishに結果がないとき、ルールに合わない返答として扱う", map[string]any{"type": "finish"}},
		{"unachievableに原因がないとき、ルールに合わない返答として扱う", map[string]any{"type": "finish", "outcome": "unachievable"}},
		{"achievedに原因があるとき、ルールに合わない返答として扱う", map[string]any{"type": "finish", "outcome": "achieved", "reason": "unknown"}},
	}
	for _, tt := range breakTests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := llm.ParseAnswer(answerJSON(t, tt.fields))

			// assert
			answerErr, ok := errors.AsType[*llm.AnswerError](err)
			if !ok || answerErr.Reason != llm.AnswerBreaksRule || !errors.Is(err, run.ErrInvalidAction) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	t.Run("JSONとしてパースできないとき、読めない返答として扱う", func(t *testing.T) {
		// act
		_, err := llm.ParseAnswer("次は契約情報です")

		// assert
		answerErr, ok := errors.AsType[*llm.AnswerError](err)
		if !ok || answerErr.Reason != llm.AnswerUnreadable || !errors.Is(err, run.ErrInvalidAction) {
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
