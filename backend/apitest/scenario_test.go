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
	step      int32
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

	sc.Step(`^目的"([^"]*)"で画面"([^"]+)"から始める$`, s.start)
	sc.Step(`^キー"([^"]*)"を付けて、目的"([^"]*)"で画面"([^"]+)"から始める$`, s.startWithKey)
	sc.Step(`^同じキーで、目的"([^"]*)"で画面"([^"]+)"から始める$`, s.startWithSameKey)
	sc.Step(`^目的"([^"]*)"で、内容が(\d+)文字の画面から始める$`, s.startWithLongContent)
	sc.Step(`^出来事"([^"]+)"で画面"([^"]+)"に進む$`, s.continueWithEvent)
	sc.Step(`^ステップ(\d+)を最後に表示したものとして、出来事"([^"]+)"で画面"([^"]+)"に進む$`, s.continueFromStep)
	sc.Step(`^操作に(成功|失敗)して、画面"([^"]+)"に進む$`, s.continueOperated)
	sc.Step(`^操作に成功して、画面"([^"]+)"に(\d+)回進む$`, s.continueOperatedTimes)
	sc.Step(`^選択肢(\d+)を回答にして、画面"([^"]+)"に進む$`, s.answerOption)
	sc.Step(`^回答"([^"]+)"を自由記述で送って、画面"([^"]+)"に進む$`, s.answerText)
	sc.Step(`^新しい目的"([^"]+)"を送って、画面"([^"]+)"に進む$`, s.sendGoal)
	sc.Step(`^run_id"([^"]+)"のやり取りを、画面"([^"]+)"で続ける$`, s.continueOther)
	sc.Step(`^同じリクエストを再送する$`, s.resend)
	sc.Step(`^パス"([^"]+)"にPOSTする$`, s.postToPath)

	sc.Step(`^ステータスが(\d+)である$`, s.statusIs)
	sc.Step(`^problemのtypeが"([^"]+)"である$`, s.problemTypeIs)
	sc.Step(`^ステップの番号が(\d+)である$`, s.stepIs)
	sc.Step(`^操作の種類が"([^"]+)"である$`, s.actionTypeIs)
	sc.Step(`^ページに対する操作が"([^"]+)"で、要素のインデックスが(\d+)である$`, s.operationIs)
	sc.Step(`^枠で囲む要素が"([^"]*)"である$`, s.actionTargetsAre)
	sc.Step(`^操作の選択肢が"([^"]+)"である$`, s.actionOptionsAre)
	sc.Step(`^結果が"([^"]+)"で、原因が"([^"]*)"である$`, s.outcomeIs)
	sc.Step(`^前の依頼が済んだと返る$`, s.previousDoneIsTrue)
	sc.Step(`^前の依頼が済んだかは返らない$`, s.previousDoneIsAbsent)
	sc.Step(`^run_idがUUIDである$`, s.runIDIsUUID)
	sc.Step(`^レスポンスにメモが含まれない$`, s.responseHasNoNote)
	sc.Step(`^レスポンスが前のレスポンスと同じである$`, s.responseIsSame)
	sc.Step(`^LLMが(\d+)回呼ばれた$`, s.navigatorCalled)
	sc.Step(`^最後にLLMへ渡した目的が"([^"]+)"である$`, s.goalIs)
	sc.Step(`^最後にLLMへ渡した出来事が"([^"]+)"である$`, s.latestEventIs)
	sc.Step(`^最後にLLMへ渡した出来事の回答が"([^"]+)"である$`, s.latestAnswerIs)
	sc.Step(`^最後にLLMへ渡した履歴の(\d+)ステップ目の(タイトル|種類|要素の文言|出来事|回答|目的|メモ|質問|依頼の内容|結果)が"([^"]*)"である$`, s.historyFieldIs)
	sc.Step(`^最後にLLMへ渡した履歴の(\d+)ステップ目の判断が表示されなかったものになっている$`, s.historyStepIsHidden)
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
	action, err := run.NewAction(run.ActionSpec{
		Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: &target}, Label: "ここ", Message: "ここを押します",
	})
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

func (s *scenario) continueWithEvent(eventType, pageName string) error {
	return s.continueWith(s.runID, s.step, oapi.Event{Type: oapi.EventType(eventType)}, pageName)
}

func (s *scenario) continueFromStep(base int, eventType, pageName string) error {
	return s.continueWith(s.runID, int32(base), oapi.Event{Type: oapi.EventType(eventType)}, pageName) //nolint:gosec // シナリオのステップの番号は小さい
}

func (s *scenario) continueOperated(outcome, pageName string) error {
	succeeded := outcome == "成功"
	return s.continueWith(s.runID, s.step, oapi.Event{Type: oapi.Operated, Succeeded: &succeeded}, pageName)
}

func (s *scenario) continueOperatedTimes(pageName string, times int) error {
	for i := range times {
		if err := s.continueOperated("成功", pageName); err != nil {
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
	return s.continueWith(s.runID, s.step, oapi.Event{Type: oapi.Answered, Answer: &oapi.Answer{Option: &n}}, pageName)
}

func (s *scenario) answerText(text, pageName string) error {
	return s.continueWith(s.runID, s.step, oapi.Event{Type: oapi.Answered, Answer: &oapi.Answer{Text: &text}}, pageName)
}

func (s *scenario) sendGoal(goal, pageName string) error {
	return s.continueWith(s.runID, s.step, oapi.Event{Type: oapi.Goal, Goal: &goal}, pageName)
}

func (s *scenario) continueOther(runID, pageName string) error {
	goal := "住所を変えたい"
	return s.continueWith(runID, 1, oapi.Event{Type: oapi.Goal, Goal: &goal}, pageName)
}

// continueWith は、runID の Run を、最後に表示したステップの番号 base、出来事 event、画面 pageName で続けるリクエストを送信する。
func (s *scenario) continueWith(runID string, base int32, event oapi.Event, pageName string) error {
	page, err := s.page(pageName)
	if err != nil {
		return err
	}
	body := oapi.ContinueRunRequest{BaseStep: base, Event: event, Page: page}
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
	if s.response.Code != http.StatusOK || !strings.HasPrefix(path, "/runs") {
		return nil
	}
	var resp oapi.RunResponse
	if err := json.Unmarshal(s.response.Body.Bytes(), &resp); err != nil {
		return err
	}
	s.runID, s.step = resp.RunId.String(), resp.Step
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

func (s *scenario) stepIs(want int) error {
	resp, err := s.runResponse()
	if err != nil {
		return err
	}
	if int(resp.Step) != want {
		return fmt.Errorf("step = %d, want %d", resp.Step, want)
	}
	return nil
}

func (s *scenario) operationIs(kind string, target int) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	op := action.Operation
	if op == nil || string(op.Kind) != kind || op.Target == nil || int(*op.Target) != target {
		return fmt.Errorf("operation = %+v, want %s %d", op, kind, target)
	}
	return nil
}

func (s *scenario) actionTargetsAre(want string) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	var got []string
	if action.Targets != nil {
		for _, t := range *action.Targets {
			got = append(got, strconv.Itoa(int(t)))
		}
	}
	if strings.Join(got, "/") != want {
		return fmt.Errorf("targets = %q, want %q", strings.Join(got, "/"), want)
	}
	return nil
}

func (s *scenario) outcomeIs(outcome, reason string) error {
	action, err := s.action()
	if err != nil {
		return err
	}
	gotOutcome, gotReason := "", ""
	if action.Outcome != nil {
		gotOutcome = string(*action.Outcome)
	}
	if action.Reason != nil {
		gotReason = string(*action.Reason)
	}
	if gotOutcome != outcome || gotReason != reason {
		return fmt.Errorf("outcome = %q, reason = %q, want %q, %q", gotOutcome, gotReason, outcome, reason)
	}
	return nil
}

func (s *scenario) previousDoneIsTrue() error {
	resp, err := s.runResponse()
	if err != nil {
		return err
	}
	if resp.PreviousDone == nil || !*resp.PreviousDone {
		return fmt.Errorf("previous_done = %v, want true", resp.PreviousDone)
	}
	return nil
}

func (s *scenario) previousDoneIsAbsent() error {
	if strings.Contains(s.response.Body.String(), `"previous_done"`) {
		return fmt.Errorf("返答に previous_done がある: %s", s.response.Body.String())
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

func (s *scenario) goalIs(want string) error {
	input, ok := s.navigator.lastInput()
	if !ok {
		return errors.New("LLM が呼ばれていない")
	}
	if input.Goal != want {
		return fmt.Errorf("goal = %q, want %q", input.Goal, want)
	}
	return nil
}

func (s *scenario) latestEventIs(want string) error {
	input, ok := s.navigator.lastInput()
	if !ok {
		return errors.New("LLM が呼ばれていない")
	}
	if got := eventName(input.Event); got != want {
		return fmt.Errorf("event = %q, want %q", got, want)
	}
	return nil
}

func (s *scenario) latestAnswerIs(want string) error {
	input, ok := s.navigator.lastInput()
	if !ok {
		return errors.New("LLM が呼ばれていない")
	}
	if input.Event.Answer != want {
		return fmt.Errorf("answer = %q, want %q", input.Event.Answer, want)
	}
	return nil
}

func (s *scenario) historyFieldIs(index int, field, want string) error {
	item, err := s.historyItem(index)
	if err != nil {
		return err
	}
	message := item.Message
	got := map[string]string{
		"タイトル": item.Title, "種類": string(item.ActionType), "要素の文言": strings.Join(item.TargetTexts, "/"),
		"出来事": eventName(item.Event), "回答": item.Event.Answer, "目的": item.Event.Goal, "メモ": item.Note,
		"質問": message, "依頼の内容": message, "結果": string(item.Outcome),
	}[field]
	if got != want {
		return fmt.Errorf("%s = %q, want %q", field, got, want)
	}
	return nil
}

func (s *scenario) historyStepIsHidden(index int) error {
	item, err := s.historyItem(index)
	if err != nil {
		return err
	}
	if !item.Hidden || item.ActionType != "" {
		return fmt.Errorf("hidden = %v, action type = %q, want hidden without action", item.Hidden, item.ActionType)
	}
	return nil
}

// historyItem は、最後に LLM へ渡した履歴の index ステップ目（1 から）を返す。
func (s *scenario) historyItem(index int) (run.HistoryItem, error) {
	input, ok := s.navigator.lastInput()
	if !ok {
		return run.HistoryItem{}, errors.New("LLM が呼ばれていない")
	}
	if index < 1 || index > len(input.History) {
		return run.HistoryItem{}, fmt.Errorf("履歴は %dステップしかない", len(input.History))
	}
	return input.History[index-1], nil
}

// eventName は、出来事の種類を、シナリオで使う名前に変換して返す。
// operated は、成功したかを付けて operated（失敗）のように返す。
func eventName(e run.HistoryEvent) string {
	if e.Type == run.Operated && !e.Succeeded {
		return "operated（失敗）"
	}
	return string(e.Type)
}

// runResponse は、最後の返答を返す。
func (s *scenario) runResponse() (oapi.RunResponse, error) {
	var resp oapi.RunResponse
	if err := json.Unmarshal(s.response.Body.Bytes(), &resp); err != nil {
		return oapi.RunResponse{}, fmt.Errorf("返答をパースできない: %w (body = %s)", err, s.response.Body.String())
	}
	return resp, nil
}

// action は、最後の返答の操作を返す。
func (s *scenario) action() (oapi.Action, error) {
	resp, err := s.runResponse()
	return resp.Action, err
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
// 要素のインデックスと選択肢は「/」で区切る。要素のインデックスは、operate では操作する要素、request では枠で囲む要素を表す。
func decisionOf(row map[string]string) (run.Decision, error) {
	spec := run.ActionSpec{
		Type: run.ActionType(row["種類"]), Label: row["文言"], Message: row["説明"],
		Outcome: run.Outcome(row["結果"]), Reason: run.Reason(row["原因"]),
	}
	targets, err := parseTargets(row["要素のインデックス"])
	if err != nil {
		return run.Decision{}, err
	}
	switch spec.Type {
	case run.Operate:
		op := &run.OperationSpec{Kind: run.OperationKind(row["操作"]), Value: row["値"]}
		if len(targets) > 0 {
			op.Target = &targets[0]
		}
		spec.Operation = op
	case run.Request:
		spec.Targets = targets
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
	decision := run.Decision{Action: action, Note: row["メモ"]}
	if row["済んだ"] == "はい" {
		decision.PreviousDone = new(true)
	}
	return decision, nil
}

// parseTargets は、「/」で区切った要素のインデックスの文字列 s をパースして返す。
func parseTargets(s string) ([]int, error) {
	if s == "" {
		return nil, nil
	}
	var targets []int
	for t := range strings.SplitSeq(s, "/") {
		n, err := strconv.Atoi(t)
		if err != nil {
			return nil, fmt.Errorf("要素のインデックス %q: %w", t, err)
		}
		targets = append(targets, n)
	}
	return targets, nil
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

// Decide は、キューの操作を順に返し、キューが空になると fallback を返す。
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
