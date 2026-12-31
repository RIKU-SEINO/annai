// results/extracted.json の各問題をClaudeに尋ね、正しい要素を指せたかをモデルごとに採点する
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

func main() {
	root := flag.String("root", "..", "experiments/locate-target のパス")
	models := flag.String("models", "claude-haiku-5-5,claude-sonnet-5-6,claude-opus-5-6", "使うモデル。カンマ区切り")
	effort := flag.String("effort", "medium", "low / medium / high / xhigh / max")
	only := flag.String("only", "", "このidを含む問題だけを解く")
	reader := flag.String("reader", "page-agent", "読み取り方。extract の --reader と合わせる")
	flag.Parse()

	in, err := readExtracted(filepath.Join(*root, "results", fmt.Sprintf("extracted-%s.json", *reader)))
	if err != nil {
		log.Fatal(err)
	}
	if in.Reader != *reader {
		log.Fatalf("extracted の読み取り方が %s で、-reader と合わない", in.Reader)
	}
	system, err := systemPrompt(*reader)
	if err != nil {
		log.Fatal(err)
	}
	client := anthropic.NewClient()
	var summaries []summary
	for _, model := range strings.Split(*models, ",") {
		model = strings.TrimSpace(model)
		fmt.Printf("\n== %s ==\n", model)
		s, fatal, err := run(client, *root, in, system, model, *effort, *only)
		if err != nil {
			log.Fatal(err)
		}
		summaries = append(summaries, s)
		if fatal {
			break
		}
	}
	printSummaries(summaries, *reader, *effort)
}

// run は1つのモデルで全問を解き、結果を書き出す。fatal は、続けても意味がないエラーで止まったか
func run(client anthropic.Client, root string, in extractedFile, system, model, effort, only string) (summary, bool, error) {
	ctx := context.Background()
	started := time.Now()
	out := runFile{Reader: in.Reader, Model: model, Effort: effort, StartedAt: started.Format(time.RFC3339)}
	fatal := false

	for _, c := range in.Cases {
		if only != "" && !strings.Contains(c.ID, only) {
			continue
		}
		r, err := solve(ctx, client, system, model, effort, c)
		out.Results = append(out.Results, r)
		printResult(r)
		if isFatal(err) {
			fmt.Println("\n続けても同じエラーになるため止めた")
			fatal = true
			break
		}
	}
	out.Summary = summarize(model, out.Results)

	path := filepath.Join(root, "results", fmt.Sprintf("run-%s-%s-%s.json", started.Format("20060102-150405"), in.Reader, model))
	if err := writeRun(path, out); err != nil {
		return out.Summary, fatal, err
	}
	fmt.Printf("正解 %d / %d　結果: %s\n", out.Summary.Correct, out.Summary.Total, path)
	return out.Summary, fatal, nil
}

// solve は1問を解いて採点する。返すエラーは、続けるかを決めるためだけに使う（内容は caseResult.Error にも入る）
func solve(ctx context.Context, client anthropic.Client, system, model, effort string, c extractedCase) (caseResult, error) {
	r := caseResult{ID: c.ID, Goal: c.Goal, Expect: c.Expect}
	start := time.Now()
	a, u, err := askAction(ctx, client, model, effort, system, c.Goal, c.Page)
	r.Seconds = time.Since(start).Seconds()
	r.InputTokens, r.OutputTokens = u.input, u.output
	if err != nil {
		r.Error = err.Error()
		return r, err
	}
	r.Action = &a
	r.Correct = grade(c.Expect, a)
	return r, nil
}
