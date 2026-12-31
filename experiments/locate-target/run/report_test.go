package main

import (
	"math"
	"testing"
)

func TestPercentile(t *testing.T) {
	sorted := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if got := percentile(sorted, 0.5); got != 5 {
		t.Errorf("p50 = %v, want 5", got)
	}
	if got := percentile(sorted, 0.9); got != 9 {
		t.Errorf("p90 = %v, want 9", got)
	}
	if got := percentile([]float64{3}, 0.9); got != 3 {
		t.Errorf("1件のp90 = %v, want 3", got)
	}
}

func TestSummarize(t *testing.T) {
	results := []caseResult{
		{Correct: true, InputTokens: 1000, OutputTokens: 100, Seconds: 1},
		{Correct: false, InputTokens: 3000, OutputTokens: 300, Seconds: 3},
		{Error: "断られた", InputTokens: 999999, Seconds: 99},
	}
	s := summarize("claude-sonnet-5-6", results)
	if s.Correct != 1 || s.Total != 3 || s.Errors != 1 {
		t.Fatalf("件数 = %+v", s)
	}
	if s.AvgInputTokens != 2000 || s.AvgOutputTokens != 200 {
		t.Errorf("平均トークン = %v / %v、エラーの問題を除いて 2000 / 200 のはず", s.AvgInputTokens, s.AvgOutputTokens)
	}
	// (2000*2 + 200*10) / 1e6 = 0.006
	if math.Abs(s.CostPerCase-0.006) > 1e-12 {
		t.Errorf("1問の費用 = %v, want 0.006", s.CostPerCase)
	}
}

func TestSummarizeUnknownModel(t *testing.T) {
	s := summarize("unknown", []caseResult{{InputTokens: 10, OutputTokens: 1, Seconds: 1}})
	if s.CostPerCase != 0 {
		t.Errorf("単価を知らないモデルの費用 = %v, want 0", s.CostPerCase)
	}
}
