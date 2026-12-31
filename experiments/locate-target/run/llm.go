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

const systemPrompt = `あなたは、初めて使うWebサイトで利用者の用事を手伝う案内役です。
利用者の依頼と、いま開いている画面の構造を受け取り、次にすべき操作を1つだけ決めます。

画面の構造の読み方：
- *[番号]<タグ 属性>文言 /> は、押したり入力したりできる要素です。番号で指します
- 番号のない行は、画面に書かれている文章です。要素の意味を判断する手がかりにします
- 字下げは、要素の入れ子を表します

操作の種類：
- click：要素を押す。target に番号を入れる
- input：入力欄に入力するか、選択肢から選ぶ。target に番号、value に入れる内容を入れる
- explain：この画面では進められないときや、確信が持てないときに、説明だけをする。target は null
- finish：用事がもう終わっているとき

決まり：
- 画面にない要素の番号を作らない
- 確信が持てないときは、推測で押させずに explain を選び、分からないことを正直に伝える
- label は、押す場所の横に出す短い文言（15文字程度まで）。click と input のときだけ入れる
- message は、なぜその操作なのかを利用者に伝える1〜2文の説明`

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
func askAction(ctx context.Context, client anthropic.Client, model, effort, goal string, page pageSnapshot) (action, usage, error) {
	params := buildParams(model, effort, goal, page)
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

func buildParams(model, effort, goal string, page pageSnapshot) anthropic.BetaMessageNewParams {
	user := fmt.Sprintf("依頼：%s\n\n画面のタイトル：%s\n\n画面の構造：\n%s", goal, page.Title, page.Content)
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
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
