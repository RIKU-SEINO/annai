package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// LLMが返す操作（docs/design.md の action）
type action struct {
	Type    string  `json:"type"`
	Target  *int    `json:"target"`
	Value   *string `json:"value"`
	Label   *string `json:"label"`
	Message string  `json:"message"`
}

// usage は1問で使ったトークン。尋ね直したときは合計する
type usage struct{ input, output int64 }

const promptIntro = `あなたは、初めて使うWebサイトで利用者が目的を果たすのを手伝う案内役です。
利用者の依頼と、いま開いている画面の構造を受け取り、次にすべき操作を1つだけ決めます。
`

// 画面の構造の読み方。読み取り方（extract の --reader）ごとに形式が違う
var formatGuides = map[string]string{
	"page-agent": `
画面の構造の読み方：
- *[番号]<タグ 属性>文言 /> は、押したり入力したりできる要素です。番号で指します
- 番号のない行は、画面に書かれている文章です。要素の意味を判断する手がかりにします
- 字下げは、要素の入れ子を表します
`,
	"ax": `
画面の構造の読み方：
- [番号] 役割 "名前" は、押したり入力したりできる要素です。番号で指します
  - 役割は link（リンク）、button（ボタン）、textbox（入力欄）、combobox（選択肢）、tab（タブ）、clickable（押せると推定した要素）など
  - expanded=false は閉じている、checked=true は選ばれている、disabled は押せない、を表します
  - options: は選択肢の一覧です
- heading(数字) は見出しで、数字は見出しの階層です
- img "名前" は画像で、名前は画像の説明です
- table の下の | で区切った行は、表の1行です
- banner、navigation、main などは画面の区画で、その下の字下げした行が区画の中身です
- そのほかの行は、画面に書かれている文章です。要素の意味を判断する手がかりにします
`,
}

const promptRules = `
操作の種類：
- click：要素を押す。target に番号を入れる
- input：入力欄に入力するか、選択肢から選ぶ。target に番号、value に入れる内容を入れる
- explain：説明だけをする。target は null。次のときに使う
  - 依頼が情報を知りたいもので、画面の内容から答えられるとき
  - この画面では進められないときや、確信が持てないとき
- finish：依頼された操作（申し込み、変更など）が、すでに終わっているとき。情報を答えるだけのときは使わない

決まり：
- 画面にない要素の番号を作らない
- 確信が持てないときは、推測で押させずに explain を選び、分からないことを正直に伝える
- label は、押す場所の横に出す短い文言（15文字程度まで）。click と input のときだけ入れる
- message は、なぜその操作なのかを利用者に伝える1〜2文の説明`

func systemPrompt(reader string) (string, error) {
	guide, ok := formatGuides[reader]
	if !ok {
		return "", fmt.Errorf("知らない読み取り方: %s", reader)
	}
	return promptIntro + guide + promptRules, nil
}

var actionSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "type": { "type": "string", "enum": ["click", "input", "explain", "finish"] },
    "target": { "type": ["integer", "null"] },
    "value": { "type": ["string", "null"] },
    "label": { "type": ["string", "null"] },
    "message": { "type": "string" }
  },
  "required": ["type", "target", "value", "label", "message"],
  "additionalProperties": false
}`)

var errSchemaFailed = errors.New("出力が形に合わなかった")

// askAction は、依頼と画面をClaudeに渡し、次の操作を1つ受け取る。
// 出力が形に合わなかったときだけ、1回だけ尋ね直す
func askAction(ctx context.Context, client anthropic.Client, model, effort, system, goal string, page pageSnapshot) (action, usage, error) {
	params := buildParams(model, effort, system, goal, page)
	var a action
	var u usage
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		var msg *anthropic.BetaMessage
		msg, err = client.Beta.Messages.New(ctx, params)
		if err != nil {
			return a, u, err
		}
		u.input += msg.Usage.InputTokens
		u.output += msg.Usage.OutputTokens
		a, err = parseAction(msg)
		if !errors.Is(err, errSchemaFailed) {
			break
		}
	}
	return a, u, err
}

func buildParams(model, effort, system, goal string, page pageSnapshot) anthropic.BetaMessageNewParams {
	user := fmt.Sprintf("依頼：%s\n\n画面のタイトル：%s\n\n画面の構造：\n%s", goal, page.Title, page.Content)
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: system}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(user))},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffort(effort),
			Format: anthropic.BetaJSONOutputFormatParam{Schema: actionSchema},
		},
	}
	if supportsFallbacks(model) {
		// 安全の判定で断られたときに、別のモデルで答え直す
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	return params
}

// Haiku 5.5 には、断られたときに別のモデルで答え直す仕組み（fallbacks）がない
func supportsFallbacks(model string) bool {
	return !strings.HasPrefix(model, "claude-haiku")
}

func parseAction(msg *anthropic.BetaMessage) (action, error) {
	var a action
	switch msg.StopReason {
	case anthropic.BetaStopReasonEndTurn:
	case anthropic.BetaStopReasonSchemaEnforcementFailed:
		return a, errSchemaFailed
	case anthropic.BetaStopReasonRefusal:
		return a, fmt.Errorf("断られた: %s", msg.StopDetails.Explanation)
	default:
		return a, fmt.Errorf("途中で止まった: %s", msg.StopReason)
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	if err := json.Unmarshal([]byte(text.String()), &a); err != nil {
		return a, fmt.Errorf("%w: %v", errSchemaFailed, err)
	}
	return a, nil
}

// isFatal は、どの問題でも同じ結果になるエラー（認証、残高、リクエストの形）かを返す
func isFatal(err error) bool {
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case 400, 401, 403, 404:
		return true
	}
	return false
}
