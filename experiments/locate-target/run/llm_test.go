package main

import (
	"strings"
	"testing"
)

func TestSystemPrompt(t *testing.T) {
	for reader, marker := range map[string]string{"page-agent": "*[番号]<タグ", "ax": "[番号] 役割"} {
		p, err := systemPrompt(reader)
		if err != nil {
			t.Fatalf("%s: %v", reader, err)
		}
		if !strings.Contains(p, marker) || !strings.Contains(p, "操作の種類") {
			t.Errorf("%s のプロンプトに読み方か操作の説明が入っていない", reader)
		}
	}
	if _, err := systemPrompt("unknown"); err == nil {
		t.Error("知らない読み取り方でエラーにならない")
	}
}
