package main

import "testing"

func intPtr(v int) *int { return &v }

func TestGrade(t *testing.T) {
	tests := []struct {
		name   string
		expect expectation
		action action
		want   bool
	}{
		{"正解の番号を押す", expectation{Type: "click", Indices: []int{5, 10}}, action{Type: "click", Target: intPtr(10)}, true},
		{"別の番号を押す", expectation{Type: "click", Indices: []int{5}}, action{Type: "click", Target: intPtr(6)}, false},
		{"選ぶ問題で正解の番号に入力する", expectation{Type: "input", Indices: []int{4}}, action{Type: "input", Target: intPtr(4)}, true},
		{"押す問題で入力として指しても正解", expectation{Type: "click", Indices: []int{4}}, action{Type: "input", Target: intPtr(4)}, true},
		{"押す問題で説明だけする", expectation{Type: "click", Indices: []int{5}}, action{Type: "explain"}, false},
		{"番号がない", expectation{Type: "click", Indices: []int{5}}, action{Type: "click"}, false},
		{"進められない問題で説明だけする", expectation{Type: "explain"}, action{Type: "explain"}, true},
		{"進められない問題で押す", expectation{Type: "explain"}, action{Type: "click", Target: intPtr(1)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := grade(tt.expect, tt.action); got != tt.want {
				t.Errorf("grade() = %v, want %v", got, tt.want)
			}
		})
	}
}
