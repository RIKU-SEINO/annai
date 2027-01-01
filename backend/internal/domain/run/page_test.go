package run_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

func TestNewPage(t *testing.T) {
	// arrange
	tests := []struct {
		name    string
		url     string
		format  string
		content string
		wantURL string
		wantErr error
	}{
		{"クエリとフラグメントがあるとき、除いたURLを保持する", "https://example.com/mypage?mail=a@example.com#top", "page-agent/1", pageContent, "https://example.com/mypage", nil},
		{"URLに認証情報があるとき、除いたURLを保持する", "https://user:pass@example.com/a", "page-agent/1", pageContent, "https://example.com/a", nil},
		{"相対URLのとき、ErrInvalidInputを返す", "/mypage", "page-agent/1", pageContent, "", run.ErrInvalidInput},
		{"httpでもhttpsでもないとき、ErrInvalidInputを返す", "chrome://settings", "page-agent/1", pageContent, "", run.ErrInvalidInput},
		{"対応していない取得形式のとき、ErrInvalidInputを返す", "https://example.com/", "page-agent/2", pageContent, "", run.ErrInvalidInput},
		{"画面の構造が空のとき、ErrInvalidInputを返す", "https://example.com/", "page-agent/1", " ", "", run.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			p, err := run.NewPage(tt.url, "題", tt.format, tt.content)

			// assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && p.URL() != tt.wantURL {
				t.Fatalf("URL() = %q, want %q", p.URL(), tt.wantURL)
			}
		})
	}
}

func TestNewPage_lengths(t *testing.T) {
	// arrange
	origin := "https://example.com/"
	maxURL := origin + strings.Repeat("a", run.MaxURLLength-len(origin))
	longPath := maxURL + "a"
	tests := []struct {
		name    string
		url     string
		title   string
		content string
		wantErr error
	}{
		{"URLが上限の文字数のとき、Pageを生成する", maxURL, "題", pageContent, nil},
		{"内容が上限の文字数のとき、Pageを生成する", "https://example.com/", "題", pageContent + strings.Repeat("あ", run.MaxContentLength-utf8.RuneCountInString(pageContent)), nil},
		{"タイトルが上限の文字数のとき、Pageを生成する", "https://example.com/", strings.Repeat("あ", run.MaxTitleLength), pageContent, nil},
		{"URLが上限の文字数を超えるとき、ErrInvalidInputを返す", longPath, "題", pageContent, run.ErrInvalidInput},
		{"タイトルが上限の文字数を超えるとき、ErrInvalidInputを返す", "https://example.com/", strings.Repeat("あ", run.MaxTitleLength+1), pageContent, run.ErrInvalidInput},
		{"内容が上限の文字数を超えるとき、ErrTooLargeを返す", "https://example.com/", "題", pageContent + strings.Repeat("あ", run.MaxContentLength-utf8.RuneCountInString(pageContent)+1), run.ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			_, err := run.NewPage(tt.url, tt.title, "page-agent/1", tt.content)

			// assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestPage_Has(t *testing.T) {
	// arrange
	p, err := run.NewPage("https://example.com/", "題", "page-agent/1", pageContent)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		target int
		want   bool
	}{
		{"画面にある要素のインデックスのとき、trueを返す", 1, true},
		{"`*`の付いた要素のインデックスのとき、trueを返す", 12, true},
		{"画面にない要素のインデックスのとき、falseを返す", 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got := p.Has(tt.target)

			// assert
			if got != tt.want {
				t.Fatalf("Has(%d) = %v, want %v", tt.target, got, tt.want)
			}
		})
	}
}

func TestPage_Targets(t *testing.T) {
	t.Run("要素のインデックスが複数あるとき、昇順に返す", func(t *testing.T) {
		// arrange
		p, err := run.NewPage("https://example.com/", "題", "page-agent/1", "*[12]<a >b />\n[1]<a >a />")
		if err != nil {
			t.Fatal(err)
		}

		// act
		got := p.Targets()

		// assert
		if len(got) != 2 || got[0] != 1 || got[1] != 12 {
			t.Fatalf("Targets() = %v", got)
		}
	})
}

// pageContent は、テストで使う画面の構造を表す。
// 要素のインデックス 1 と 12 を含む。
const pageContent = "請求書\n[1]<a >契約情報 />\n*[12]<button type=submit>変更する />"

// mustPage は、pageContent の Page を返す。
func mustPage(t *testing.T) run.Page {
	t.Helper()
	p, err := run.NewPage("https://example.com/contract", "契約情報", "page-agent/1", pageContent)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
