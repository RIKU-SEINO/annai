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
const PromptVersion = "navigator/9"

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
var tagPattern = regexp.MustCompile(`(?i)<\s*/?\s*(?:goal|history|event|page_title|page)\b[^>]*>`)

// bracketEscaper は、山括弧を、区切りと解釈されない全角の文字に置き換える。
var bracketEscaper = strings.NewReplacer("<", "＜", ">", "＞")

// lineBreakRemover は、改行を空白に置き換える。
var lineBreakRemover = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

// UserMessage は、目的、履歴、出来事、画面から LLM に送る文を生成する。
// 画面の文に含まれる指示を利用者の依頼と取り違えないよう、すべてタグで囲んでデータとして渡す。
func UserMessage(input run.NavigationInput) string {
	var b strings.Builder
	writeTagged(&b, "goal", input.Goal)
	writeTagged(&b, "history", historyText(input.History))
	writeTagged(&b, "event", latestEventText(input))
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
		line := fmt.Sprintf("%d. 出来事：%s。", i+1, eventText(h.Event))
		if h.Hidden {
			line += "判断：利用者に表示されなかった"
		} else {
			line += fmt.Sprintf("判断：「%s」で %s", oneLine(h.Title), actionText(h))
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// latestEventText は、最後に表示した操作と、その後に起きた出来事を1つの文に変換して返す。
func latestEventText(input run.NavigationInput) string {
	text := eventText(input.Event)
	if input.PreviousAction != "" {
		text = "最後に表示した操作は " + string(input.PreviousAction) + "。その後、" + text
	}
	return text
}

// eventText は、出来事を1つの文に変換して返す。
func eventText(e run.HistoryEvent) string {
	switch e.Type {
	case run.GoalEvent:
		return "利用者が目的を依頼した「" + oneLine(e.Goal) + "」"
	case run.Operated:
		if e.Succeeded {
			return "annai が操作を実行した"
		}
		return "annai が操作を実行できなかった"
	case run.Answered:
		return "利用者が回答した「" + oneLine(e.Answer) + "」"
	default:
		return eventTexts[e.Type]
	}
}

// eventTexts は、値を持たない出来事の種類ごとの文を表す。
var eventTexts = map[run.EventType]string{
	run.Cancelled: "利用者が操作を中止した",
	run.Changed:   "annai の操作以外で、ページが変化した",
	run.Completed: "利用者が、依頼した操作を完了したと伝えた",
	run.Skipped:   "利用者が、依頼か質問をスキップした",
}

// actionText は、ステップの操作を1つの文に変換して返す。
func actionText(h run.HistoryItem) string {
	var b strings.Builder
	b.WriteString(string(h.ActionType))
	if h.OperationKind != "" {
		b.WriteString(" " + string(h.OperationKind))
	}
	if h.Confirm {
		b.WriteString("（確認してから実行）")
	}
	for _, t := range h.TargetTexts {
		b.WriteString("「" + oneLine(t) + "」")
	}
	if h.Value != "" {
		b.WriteString("に「" + oneLine(h.Value) + "」")
	}
	if h.Outcome != "" {
		b.WriteString("（" + string(h.Outcome))
		if h.Reason != "" {
			b.WriteString("、" + string(h.Reason))
		}
		b.WriteString("）")
	}
	if h.Message != "" {
		b.WriteString("「" + oneLine(h.Message) + "」")
	}
	if h.Note != "" {
		b.WriteString("。メモ：" + oneLine(h.Note))
	}
	return b.String()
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
