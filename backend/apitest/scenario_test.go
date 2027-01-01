package apitest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cucumber/godog"
	"github.com/google/uuid"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler"
	"github.com/RIKU-SEINO/annai/backend/internal/handler/oapi"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
	"github.com/RIKU-SEINO/annai/backend/internal/infra/system"
	"github.com/RIKU-SEINO/annai/backend/internal/usecase"
)

// pageFormat は、シナリオの画面の取得形式を表す。
const pageFormat = "page-agent/1"

// request は、送信したリクエストを表す。
type request struct {
	path string
	key  string
	body []byte
}

// scenario は、1つのシナリオの状態を表す。
type scenario struct {
	navigator *scriptedNavigator
	server    http.Handler
	pages     map[string]oapi.Page
	runID     string
	last      request
	response  *httptest.ResponseRecorder
	previous  *httptest.ResponseRecorder
}

// newScenario は、保存先と、シナリオで定義した操作を返す LLM のフェイクからサーバーを構築し、scenario を生成する。
func newScenario(runRepository run.Repository, store idempotency.Store) *scenario {
	navigator := &scriptedNavigator{}
	runUsecase := usecase.NewRunService(runRepository, navigator, system.Clock{}, system.IDGenerator{})
	server := handler.NewRouter(handler.NewServer(runUsecase), store, handler.RouterOptions{
		Idempotency:    idempotency.Options{Now: time.Now, LockTTL: 2 * time.Minute, ResponseTTL: time.Hour},
		RequestTimeout: time.Minute,
	})
	return &scenario{navigator: navigator, server: server, pages: map[string]oapi.Page{}}
}

// register は、Gherkin のステップの文と処理を sc に登録する。
func (s *scenario) register(sc *godog.ScenarioContext) {
	sc.Step(`^次の画面がある:$`, s.definePages)
	sc.Step(`^LLMは次の操作を順に返す:$`, s.scriptActions)
	sc.Step(`^LLMは何度でも要素のインデックス(\d+)をクリックする操作を返す$`, s.repeatClick)

	sc.Step(`^目的"([^"]*)"で画面"([^"]+)"から案内を始める$`, s.start)
	sc.Step(`^キー"([^"]*)"を付けて、目的"([^"]*)"で画面"([^"]+)"から案内を始める$`, s.startWithKey)
	sc.Step(`^同じキーで、目的"([^"]*)"で画面"([^"]+)"から案内を始める$`, s.startWithSameKey)
	sc.Step(`^目的"([^"]*)"で、内容が(\d+)文字の画面から案内を始める$`, s.startWithLongContent)
	sc.Step(`^結果"([^"]+)"で画面"([^"]+)"に進む$`, s.continueRun)
	sc.Step(`^結果"([^"]+)"で画面"([^"]+)"に(\d+)回進む$`, s.continueRunTimes)
	sc.Step(`^選択肢(\d+)を回答にして、画面"([^"]+)"に進む$`, s.answerOption)
	sc.Step(`^回答"([^"]+)"を自由記述で送って、画面"([^"]+)"に進む$`, s.answerText)
	sc.Step(`^run_id"([^"]+)"の案内を、画面"([^"]+)"で続ける$`, s.continueOther)
	sc.Step(`^同じリクエストを再送する$`, s.resend)
	sc.Step(`^パス"([^"]+)"にPOSTする$`, s.postToPath)

	sc.Step(`^ステータスが(\d+)である$`, s.statusIs)
	sc.Step(`^problemのtypeが"([^"]+)"である$`, s.problemTypeIs)
	sc.Step(`^操作の種類が"([^"]+)"である$`, s.actionTypeIs)
	sc.Step(`^操作の要素のインデックスが(\d+)である$`, s.actionTargetIs)
	sc.Step(`^操作に要素のインデックスがない$`, s.actionHasNoTarget)
	sc.Step(`^操作の選択肢が"([^"]+)"である$`, s.actionOptionsAre)
	sc.Step(`^run_idがUUIDである$`, s.runIDIsUUID)
	sc.Step(`^レスポンスにメモが含まれない$`, s.responseHasNoNote)
	sc.Step(`^レスポンスが前のレスポンスと同じである$`, s.responseIsSame)
	sc.Step(`^LLMが(\d+)回呼ばれた$`, s.navigatorCalled)
	sc.Step(`^最後にLLMへ渡した履歴の(\d+)ステップ目の(タイトル|種類|要素の文言|結果|メモ|質問|依頼の内容|回答)が"([^"]*)"である$`, s.historyFieldIs)
}

// definePages は、表の画面を、名前をキーにして保持する。
func (s *scenario) definePages(table *godog.Table) error {
	rows, err := tableRows(table)
	if err != nil {
		return err
	}
	for _, row := range rows {
		s.pages[row["名前"]] = oapi.Page{Url: row["URL"], Title: row["タイトル"], Format: pageFormat, Content: row["内容"]}
	}
	return nil
}

// scriptActions は、表の操作を、LLM のフェイクが返す順にキューに追加する。
func (s *scenario) scriptActions(table *godog.Table) error {
	rows, err := tableRows(table)
	if err != nil {
		return err
	}
	for _, row := range rows {
		decision, err := decisionOf(row)
		if err != nil {
			return err
		}
		s.navigator.push(decision)
	}
	return nil
}

// repeatClick は、キューの操作がなくなった後に、要素のインデックス target をクリックする操作を返し続けるよう設定する。
func (s *scenario) repeatClick(target int) error {
	action, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Label: "ここ", Message: "ここを押します"})
	if err != nil {
		return err
	}
	s.navigator.setFallback(run.Decision{Action: action})
	return nil
}

func (s *scenario) start(goal, pageName string) error {
	return s.startWithKey(uuid.NewString(), goal, pageName)
}

func (s *scenario) startWithKey(key, goal, pageName string) error {
	page, err := s.page(pageName)
	if err != nil {
		return err
	}
	return post(s, "/runs", key, oapi.StartRunRequest{Goal: goal, Page: page})
}

func (s *scenario) startWithSameKey(goal, pageName string) error {
	return s.startWithKey(s.last.key, goal, pageName)
}

func (s *scenario) startWithLongContent(goal string, length int) error {
	page := oapi.Page{Url: "https://example.com/long", Title: "長い画面", Format: pageFormat, Content: "[1]<a >" + strings.Repeat("あ", length-len([]rune("[1]<a >")))}
	return post(s, "/runs", uuid.NewString(), oapi.StartRunRequest{Goal: goal, Page: page})
}

func (s *scenario) continueRun(result, pageName string) error {
	return s.continueWith(s.runID, result, nil, pageName)
}

func (s *scenario) continueRunTimes(result, pageName string, times int) error {
	for i := range times {
		if err := s.continueRun(result, pageName); err != nil {
			return err
		}
		if s.response.Code != http.StatusOK {
			return fmt.Errorf("%d回目で status = %d, body = %s", i+1, s.response.Code, s.response.Body.String())
		}
	}
	return nil
}

func (s *scenario) answerOption(option int, pageName string) error {
	n := int32(option) //nolint:gosec // シナリオの選択肢の番号は小さい
	return s.continueWith(s.runID, string(run.Done), &oapi.Answer{Option: &n}, pageName)
}

func (s *scenario) answerText(text, pageName string) error {
	return s.continueWith(s.runID, string(run.Done), &oapi.Answer{Text: &text}, pageName)
}

func (s *scenario) continueOther(runID, pageName string) error {
	return s.continueWith(runID, string(run.Done), nil, pageName)
}

// continueWith は、runID の Run を、result、answer、画面 pageName で続けるリクエストを送信する。
func (s *scenario) continueWith(runID, result string, answer *oapi.Answer, pageName string) error {
	page, err := s.page(pageName)
	if err != nil {
		return err
	}
	body := oapi.ContinueRunRequest{Result: oapi.StepResult(result), Answer: answer, Page: page}
	return post(s, "/runs/"+runID+"/steps", uuid.NewString(), body)
}

func (s *scenario) postToPath(path string) error {
	return s.postRaw(path, uuid.NewString(), []byte("{}"))
}

func (s *scenario) resend() error {
	s.previous = s.response
	s.response = s.send(s.last)
	return nil
}

// requestBody は、シナリオで送るリクエストの本文を表す。
type requestBody interface {
	oapi.StartRunRequest | oapi.ContinueRunRequest
}

// post は、body を path に送信し、返答を保持する。
func post[T requestBody](s *scenario, path, key string, body T) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return s.postRaw(path, key, raw)
}

// postRaw は、本文 raw を path に送信し、返答を保持する。
func (s *scenario) postRaw(path, key string, raw []byte) error {
	s.last = request{path: path, key: key, body: raw}
	s.previous = s.response
	s.response = s.send(s.last)
	if path == "/runs" && s.response.Code == http.StatusOK {
		var resp oapi.RunResponse
		if err := json.Unmarshal(s.response.Body.Bytes(), &resp); err != nil {
			return err
		}
		s.runID = resp.RunId.String()
	}
	return nil
}

// send は、req をサーバーに送信し、返答を返す。
func (s *scenario) send(req request) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, req.path, bytes.NewReader(req.body))
	r.Header.Set("Content-Type", "application/json")
	if req.key != "" {
		r.Header.Set(idempotency.HeaderName, req.key)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func (s *scenario) statusIs(want int) error {
	if s.response.Code != want {
		return fmt.Errorf("status = %d, want %d, body = %s", s.response.Code, want, s.response.Body.String())
	}
	return nil
}

func (s *scenario) problemTypeIs(want string) error {
	var p oapi.ProblemDetails
	if err := json.Unmarshal(s.response.Body.Bytes(), &p); err != nil {
		return fmt.Errorf("problem としてパースできない: %w (body = %s)", err, s.response.Body.String())
	}
	if p.Type != "/problems/"+want {
		return fmt.Errorf("type = %q, want %q", p.Type, "/problems/"+want)
	}
	return nil
}

func (s *scenario) actionTypeIs(want string) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	if string(action.Type) != want {
		return fmt.Errorf("type = %q, want %q", action.Type, want)
	}
	return nil
}

func (s *scenario) actionTargetIs(want int) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	if action.Target == nil || int(*action.Target) != want {
		return fmt.Errorf("target = %v, want %d", action.Target, want)
	}
	return nil
}

func (s *scenario) actionHasNoTarget() error {
	action, err := s.action()
	if err != nil {
		return err
	}
	if action.Target != nil {
		return fmt.Errorf("target = %d, want none", *action.Target)
	}
	return nil
}

func (s *scenario) actionOptionsAre(want string) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	var labels []string
	if action.Options != nil {
		for _, o := range *action.Options {
			labels = append(labels, o.Label)
		}
	}
	if got := strings.Join(labels, "/"); got != want {
		return fmt.Errorf("options = %q, want %q", got, want)
	}
	return nil
}

func (s *scenario) runIDIsUUID() error {
	if _, err := uuid.Parse(s.runID); err != nil {
		return fmt.Errorf("run_id = %q: %w", s.runID, err)
	}
	return nil
}

func (s *scenario) responseHasNoNote() error {
	if strings.Contains(s.response.Body.String(), `"note"`) {
		return fmt.Errorf("返答に note がある: %s", s.response.Body.String())
	}
	return nil
}

func (s *scenario) responseIsSame() error {
	if s.previous == nil {
		return errors.New("前の返答がない")
	}
	if s.response.Code != s.previous.Code || s.response.Body.String() != s.previous.Body.String() {
		return fmt.Errorf("返答が違う: %d %s / %d %s", s.previous.Code, s.previous.Body.String(), s.response.Code, s.response.Body.String())
	}
	return nil
}

func (s *scenario) navigatorCalled(want int) error {
	if got := s.navigator.calls(); got != want {
		return fmt.Errorf("LLM の呼び出し = %d回, want %d回", got, want)
	}
	return nil
}

func (s *scenario) historyFieldIs(index int, field, want string) error {
	input, ok := s.navigator.lastInput()
	if !ok {
		return errors.New("LLM が呼ばれていない")
	}
	if index < 1 || index > len(input.History) {
		return fmt.Errorf("履歴は %dステップしかない", len(input.History))
	}
	item := input.History[index-1]
	got := map[string]string{
		"タイトル": item.Title, "種類": string(item.ActionType), "要素の文言": item.TargetText, "結果": string(item.Result),
		"メモ": item.Note, "質問": item.Message, "依頼の内容": item.Message, "回答": item.Answer,
	}[field]
	if got != want {
		return fmt.Errorf("%s = %q, want %q", field, got, want)
	}
	return nil
}

// action は、最後の返答の操作を返す。
func (s *scenario) action() (oapi.Action, error) {
	var resp oapi.RunResponse
	if err := json.Unmarshal(s.response.Body.Bytes(), &resp); err != nil {
		return oapi.Action{}, fmt.Errorf("返答をパースできない: %w (body = %s)", err, s.response.Body.String())
	}
	return resp.Action, nil
}

// page は、名前 name の画面を返す。
func (s *scenario) page(name string) (oapi.Page, error) {
	p, ok := s.pages[name]
	if !ok {
		return oapi.Page{}, fmt.Errorf("画面 %q が定義されていない", name)
	}
	return p, nil
}

// tableRows は、ヘッダー行をキーにして、表の各行を返す。
func tableRows(table *godog.Table) ([]map[string]string, error) {
	if len(table.Rows) < 2 {
		return nil, errors.New("表にヘッダー行と1行以上のデータ行がない")
	}
	header := table.Rows[0].Cells
	rows := make([]map[string]string, 0, len(table.Rows)-1)
	for _, r := range table.Rows[1:] {
		row := map[string]string{}
		for i, c := range r.Cells {
			row[header[i].Value] = c.Value
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// decisionOf は、表の1行から Decision を生成する。
// 選択肢は「/」で区切る。
func decisionOf(row map[string]string) (run.Decision, error) {
	spec := run.ActionSpec{Type: run.ActionType(row["種類"]), Value: row["値"], Label: row["文言"], Message: row["説明"]}
	if t := row["要素のインデックス"]; t != "" {
		n, err := strconv.Atoi(t)
		if err != nil {
			return run.Decision{}, fmt.Errorf("要素のインデックス %q: %w", t, err)
		}
		spec.Target = &n
	}
	if o := row["選択肢"]; o != "" {
		for label := range strings.SplitSeq(o, "/") {
			spec.Options = append(spec.Options, run.Option{Label: label})
		}
	}
	action, err := run.NewAction(spec)
	if err != nil {
		return run.Decision{}, err
	}
	return run.Decision{Action: action, Note: row["メモ"]}, nil
}

// scriptedNavigator は、シナリオで定義した順に操作を返す run.Navigator を表す。
type scriptedNavigator struct {
	mu        sync.Mutex
	decisions []run.Decision
	fallback  *run.Decision
	inputs    []run.NavigationInput
}

func (n *scriptedNavigator) push(d run.Decision) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.decisions = append(n.decisions, d)
}

func (n *scriptedNavigator) setFallback(d run.Decision) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.fallback = &d
}

// Decide は、キューの操作を順に返し、キューが空になったら fallback を返す。
func (n *scriptedNavigator) Decide(_ context.Context, input run.NavigationInput) (run.Decision, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.inputs = append(n.inputs, input)
	if len(n.decisions) > 0 {
		d := n.decisions[0]
		n.decisions = n.decisions[1:]
		return d, nil
	}
	if n.fallback != nil {
		return *n.fallback, nil
	}
	return run.Decision{}, errors.New("apitest: no scripted decision")
}

func (n *scriptedNavigator) calls() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.inputs)
}

func (n *scriptedNavigator) lastInput() (run.NavigationInput, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.inputs) == 0 {
		return run.NavigationInput{}, false
	}
	return n.inputs[len(n.inputs)-1], true
}
