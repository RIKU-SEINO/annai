// Package llm は、LLM の種類によらず使う、プロンプト、返答のスキーマとパース、エラーの型を定義する。
package llm

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// PromptVersion は、プロンプトのバージョンを表す。
// プロンプトの文か返答のスキーマを変えた場合は番号を上げ、prompts/navigator/CHANGELOG.md に1行を追加する。
const PromptVersion = "navigator/7"

// navigatorPrompt は、page-agent/1 の画面に使うプロンプトを表す。
//
//go:embed prompts/navigator/prompt.md
var navigatorPrompt string

// formatPrompts は、画面の取得形式ごとのプロンプトを表す。
var formatPrompts = map[string]string{
	"page-agent/1": navigatorPrompt,
}

// SystemPrompt は、format に使うプロンプトを返す。
func SystemPrompt(format string) (string, bool) {
	p, ok := formatPrompts[format]
	return p, ok
}

// tagPattern は、区切りのタグに見える文字列に合う正規表現を表す。
// LLM は大文字や空白、属性の付いたタグも区切りと解釈しうるため、それらにも一致させる。
var tagPattern = regexp.MustCompile(`(?i)<\s*/?\s*(?:goal|history|page_title|page)\b[^>]*>`)

// bracketEscaper は、山括弧を、区切りと解釈されない全角の文字に置き換える。
var bracketEscaper = strings.NewReplacer("<", "＜", ">", "＞")

// lineBreakRemover は、改行を空白に置き換える。
var lineBreakRemover = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

// UserMessage は、目的、履歴、画面から LLM に送る文を生成する。
// 画面の文に含まれる指示を利用者の依頼と取り違えないよう、すべてタグで囲んでデータとして渡す。
func UserMessage(input run.NavigationInput) string {
	var b strings.Builder
	writeTagged(&b, "goal", input.Goal)
	writeTagged(&b, "history", historyText(input.History))
	writeTagged(&b, "page_title", input.Page.Title())
	writeTagged(&b, "page", input.Page.Content())
	return strings.TrimRight(b.String(), "\n")
}

// historyText は、履歴を1ステップ1行の文に変換して返す。
func historyText(history []run.HistoryItem) string {
	if len(history) == 0 {
		return "なし"
	}
	lines := make([]string, 0, len(history))
	for i, h := range history {
		lines = append(lines, fmt.Sprintf("%d. 「%s」で %s", i+1, oneLine(h.Title), actionText(h)))
	}
	return strings.Join(lines, "\n")
}

// actionText は、ステップの操作と結果を1つの文に変換して返す。
func actionText(h run.HistoryItem) string {
	text := string(h.ActionType)
	if h.TargetText != "" {
		text += "「" + oneLine(h.TargetText) + "」"
	}
	if h.Value != "" {
		text += "に「" + oneLine(h.Value) + "」"
	}
	if h.Message != "" {
		text += "「" + oneLine(h.Message) + "」"
	}
	if h.Answer != "" {
		text += "→ 利用者の回答「" + oneLine(h.Answer) + "」"
	}
	text += resultTexts[h.Result]
	if h.Note != "" {
		text += "。メモ：" + oneLine(h.Note)
	}
	return text
}

// resultTexts は、操作の結果ごとに履歴の行に追加する文を表す。
var resultTexts = map[run.StepResult]string{
	"":          "（結果は未着）",
	run.Done:    "",
	run.Skipped: "（提示した操作は実行されなかった）",
	run.Failed:  "（操作が失敗した）",
}

// oneLine は、s の改行を空白に置き換えて返す。
func oneLine(s string) string {
	return lineBreakRemover.Replace(s)
}

// escapeTags は、s に含まれる区切りのタグを、区切りと解釈されない文字に置き換えて返す。
func escapeTags(s string) string {
	return tagPattern.ReplaceAllStringFunc(s, bracketEscaper.Replace)
}

// writeTagged は、data を tag で囲んで b に書く。
func writeTagged(b *strings.Builder, tag, data string) {
	fmt.Fprintf(b, "<%s>\n%s\n</%s>\n\n", tag, escapeTags(data), tag)
}
