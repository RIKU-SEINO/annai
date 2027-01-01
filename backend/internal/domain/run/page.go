package run

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// supportedFormats は、プロンプトが対応している画面の取得形式を表す。
var supportedFormats = []string{"page-agent/1"}

// SupportedFormats は、プロンプトが対応している画面の取得形式のコピーを返す。
func SupportedFormats() []string {
	return slices.Clone(supportedFormats)
}

const (
	// MaxURLLength は、URL の文字数の上限を表す。
	MaxURLLength = 2048
	// MaxTitleLength は、画面のタイトルの文字数の上限を表す。
	MaxTitleLength = 200
	// MaxContentLength は、画面の内容の文字数の上限を表す。
	// 実際の画面で計測するまでの暫定の値である。
	MaxContentLength = 100_000
)

// targetPattern は、インデックスの付いた要素（例：[12]<button、*[12]<a）に合う正規表現を表す。
var targetPattern = regexp.MustCompile(`\[(\d+)\]<`)

// Page は、ブラウザ側が取得した画面を表す。
// 入力欄の値は含まない。
type Page struct {
	url     string
	title   string
	format  string
	content string
	targets map[int]struct{}
}

// NewPage は、Page を生成する。
func NewPage(rawURL, title, format, content string) (Page, error) {
	if err := checkPageLengths(rawURL, title, content); err != nil {
		return Page{}, err
	}
	pageURL, err := normalizeURL(rawURL)
	if err != nil {
		return Page{}, err
	}
	if err := checkFormat(format); err != nil {
		return Page{}, err
	}
	if strings.TrimSpace(content) == "" {
		return Page{}, fmt.Errorf("empty content: %w", ErrInvalidInput)
	}
	targets := map[int]struct{}{}
	for _, m := range targetPattern.FindAllStringSubmatch(content, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			targets[n] = struct{}{}
		}
	}
	return Page{url: pageURL, title: title, format: format, content: content, targets: targets}, nil
}

// checkPageLengths は、URL、タイトル、内容のどれかが上限を超えていれば、エラーを返す。
func checkPageLengths(rawURL, title, content string) error {
	if utf8.RuneCountInString(rawURL) > MaxURLLength {
		return fmt.Errorf("url too long: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(title) > MaxTitleLength {
		return fmt.Errorf("title too long: %w", ErrInvalidInput)
	}
	if n := utf8.RuneCountInString(content); n > MaxContentLength {
		return fmt.Errorf("content too long (runes=%d): %w", n, ErrTooLarge)
	}
	return nil
}

// normalizeURL は、rawURL からクエリ、フラグメント、認証情報を除いた URL を返す。
func normalizeURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("url not absolute http or https: %w", ErrInvalidInput)
	}
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	u.User = nil
	return u.String(), nil
}

// checkFormat は、format がプロンプトの対応している取得形式でなければ、エラーを返す。
func checkFormat(format string) error {
	if !slices.Contains(supportedFormats, format) {
		return fmt.Errorf("unsupported format: %w", ErrInvalidInput)
	}
	return nil
}

// URL は、オリジンとパスのみの URL を返す。
func (p Page) URL() string { return p.url }

// Title は、画面のタイトルを返す。
func (p Page) Title() string { return p.title }

// Format は、画面の取得形式とそのバージョンを返す。
func (p Page) Format() string { return p.format }

// Content は、取得した画面の構造を返す。
func (p Page) Content() string { return p.content }

// Targets は、画面にある要素のインデックスを昇順に返す。
func (p Page) Targets() []int {
	return slices.Sorted(maps.Keys(p.targets))
}

// Has は、インデックス target の要素が画面にあるかを返す。
func (p Page) Has(target int) bool {
	_, ok := p.targets[target]
	return ok
}

// targetText は、インデックス target の要素の文言を返す。
func (p Page) targetText(target int) string {
	marker := "[" + strconv.Itoa(target) + "]<"
	for line := range strings.Lines(p.content) {
		_, rest, ok := strings.Cut(line, marker)
		if !ok {
			continue
		}
		open := strings.Index(rest, ">")
		end := strings.LastIndex(rest, "/>")
		if open < 0 || end <= open {
			break
		}
		if text := strings.TrimSpace(rest[open+1 : end]); text != "" {
			return text
		}
		break
	}
	return "[" + strconv.Itoa(target) + "]"
}
