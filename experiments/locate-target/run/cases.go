package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// extract が書き出すファイルの形（extract/src/types.ts の ExtractedFile）
type extractedFile struct {
	Reader      string          `json:"reader"`
	GeneratedAt string          `json:"generatedAt"`
	Cases       []extractedCase `json:"cases"`
}

type extractedCase struct {
	ID     string       `json:"id"`
	Goal   string       `json:"goal"`
	Page   pageSnapshot `json:"page"`
	Expect expectation  `json:"expect"`
}

type pageSnapshot struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type expectation struct {
	Type    string `json:"type"`
	Indices []int  `json:"indices"`
}

func readExtracted(path string) (extractedFile, error) {
	var f extractedFile
	b, err := os.ReadFile(path)
	if err != nil {
		return f, fmt.Errorf("先に extract を動かす: %w", err)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("%s を読めない: %w", path, err)
	}
	return f, nil
}
