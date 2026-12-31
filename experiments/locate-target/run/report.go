package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

type caseResult struct {
	ID           string      `json:"id"`
	Goal         string      `json:"goal"`
	Expect       expectation `json:"expect"`
	Action       *action     `json:"action,omitempty"`
	Correct      bool        `json:"correct"`
	Error        string      `json:"error,omitempty"`
	InputTokens  int64       `json:"inputTokens"`
	OutputTokens int64       `json:"outputTokens"`
	Seconds      float64     `json:"seconds"`
}

type runFile struct {
	Reader    string       `json:"reader"`
	Model     string       `json:"model"`
	Effort    string       `json:"effort"`
	StartedAt string       `json:"startedAt"`
	Summary   summary      `json:"summary"`
	Results   []caseResult `json:"results"`
}

// summary は1つのモデルの集計。トークンと時間は、エラーにならなかった問題だけで数える
type summary struct {
	Model           string  `json:"model"`
	Correct         int     `json:"correct"`
	Total           int     `json:"total"`
	Errors          int     `json:"errors"`
	AvgInputTokens  float64 `json:"avgInputTokens"`
	AvgOutputTokens float64 `json:"avgOutputTokens"`
	P50Seconds      float64 `json:"p50Seconds"`
	P90Seconds      float64 `json:"p90Seconds"`
	// 1問あたりの費用（ドル）。単価を知らないモデルでは0
	CostPerCase float64 `json:"costPerCase"`
}

// 100万トークンあたりの単価（ドル、2026-12時点）。Haikuは10万トークン以下の単価
type price struct{ input, output float64 }

var prices = map[string]price{
	"claude-opus-5-6":   {4, 20},
	"claude-sonnet-5-6": {2, 10},
	"claude-haiku-5-5":  {0.10, 0.50},
}

func summarize(model string, results []caseResult) summary {
	s := summary{Model: model, Total: len(results)}
	var seconds []float64
	var inTokens, outTokens int64
	for _, r := range results {
		if r.Correct {
			s.Correct++
		}
		if r.Error != "" {
			s.Errors++
			continue
		}
		inTokens += r.InputTokens
		outTokens += r.OutputTokens
		seconds = append(seconds, r.Seconds)
	}
	n := len(seconds)
	if n == 0 {
		return s
	}
	s.AvgInputTokens = float64(inTokens) / float64(n)
	s.AvgOutputTokens = float64(outTokens) / float64(n)
	slices.Sort(seconds)
	s.P50Seconds = percentile(seconds, 0.5)
	s.P90Seconds = percentile(seconds, 0.9)
	if p, ok := prices[model]; ok {
		s.CostPerCase = (s.AvgInputTokens*p.input + s.AvgOutputTokens*p.output) / 1e6
	}
	return s
}

// percentile は、並べ替え済みの値から、最も近い順位の値を返す
func percentile(sorted []float64, q float64) float64 {
	i := int(q*float64(len(sorted))+0.5) - 1
	return sorted[max(0, min(i, len(sorted)-1))]
}

func printResult(r caseResult) {
	mark := "×"
	if r.Correct {
		mark = "○"
	}
	switch {
	case r.Error != "":
		fmt.Printf("%s %-32s エラー: %s\n", mark, r.ID, r.Error)
	case r.Action.Target != nil:
		fmt.Printf("%s %-32s %s [%d] 正解%v  %s\n", mark, r.ID, r.Action.Type, *r.Action.Target, r.Expect.Indices, r.Action.Message)
	default:
		fmt.Printf("%s %-32s %s  %s\n", mark, r.ID, r.Action.Type, r.Action.Message)
	}
}

func printSummaries(summaries []summary, reader, effort string) {
	fmt.Printf("\n## 比較（読み取り方=%s, effort=%s）\n\n", reader, effort)
	fmt.Println("| モデル | 正解 | エラー | 入力トークン（平均） | 出力トークン（平均） | 時間 p50 | 時間 p90 | 1問の費用 |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, s := range summaries {
		fmt.Printf("| %s | %d / %d | %d | %.0f | %.0f | %.1f秒 | %.1f秒 | $%.4f |\n",
			s.Model, s.Correct, s.Total, s.Errors, s.AvgInputTokens, s.AvgOutputTokens, s.P50Seconds, s.P90Seconds, s.CostPerCase)
	}
}

func writeRun(path string, v runFile) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
