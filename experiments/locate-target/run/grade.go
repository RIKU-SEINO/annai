package main

import "slices"

// grade は、explain を期待する問題は explain なら正解とする。
// それ以外は、click か input で、指した番号が正解の番号に含まれれば正解とする
func grade(e expectation, a action) bool {
	if e.Type == "explain" {
		return a.Type == "explain"
	}
	if a.Type != "click" && a.Type != "input" || a.Target == nil {
		return false
	}
	return slices.Contains(e.Indices, *a.Target)
}
