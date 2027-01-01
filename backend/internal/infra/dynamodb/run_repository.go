package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

const (
	// stepRunIDAttribute は、steps テーブルのパーティションキーの属性の名前を表す。
	stepRunIDAttribute = "run_id"
	// stepNumberAttribute は、steps テーブルのソートキー（ステップの番号）の属性の名前を表す。
	stepNumberAttribute = "step"
)

// RunRepository は、run.Repository を DynamoDB で実装する。
type RunRepository struct {
	client     *dynamodb.Client
	runsTable  string
	stepsTable string
}

var _ run.Repository = (*RunRepository)(nil)

// NewRunRepository は、RunRepository を生成する。
func NewRunRepository(client *dynamodb.Client, runsTable, stepsTable string) *RunRepository {
	return &RunRepository{client: client, runsTable: runsTable, stepsTable: stepsTable}
}

// runItem は、Run の項目を表す。
type runItem struct {
	ID      string `dynamodbav:"id"`
	Version int    `dynamodbav:"version"`
	// Steps は、保存したステップの数を表す。
	// 読み込んだステップの数と比べ、一部のステップを読み込めなかったことを検出する。
	Steps     int   `dynamodbav:"steps"`
	ExpiresAt int64 `dynamodbav:"expires_at"`
	// ExpiresAtMs は、有効期限をミリ秒で表す。
	// TTL の属性は秒単位のため、読み込むときの検証にはこちらを使う。
	ExpiresAtMs int64 `dynamodbav:"expires_at_ms"`
}

// stepItem は、ステップの項目を表す。
type stepItem struct {
	RunID  string `dynamodbav:"run_id"`
	Number int    `dynamodbav:"step"`
	// ExpiresAt は、DynamoDB が TTL で項目を削除するための時刻を表す。
	// Run と同じ時刻を書き込み、読み込んだ値は使わない。有効期限の判定には Run の値を使う。
	ExpiresAt     int64      `dynamodbav:"expires_at"`
	Base          int        `dynamodbav:"base"`
	Event         eventItem  `dynamodbav:"event"`
	URL           string     `dynamodbav:"url"`
	Title         string     `dynamodbav:"title"`
	Format        string     `dynamodbav:"format"`
	TargetTexts   []string   `dynamodbav:"target_texts"`
	Action        actionItem `dynamodbav:"action"`
	PreviousDone  *bool      `dynamodbav:"previous_done"`
	Note          string     `dynamodbav:"note"`
	Model         string     `dynamodbav:"model"`
	Effort        string     `dynamodbav:"effort"`
	PromptVersion string     `dynamodbav:"prompt_version"`
	InputTokens   int        `dynamodbav:"input_tokens"`
	OutputTokens  int        `dynamodbav:"output_tokens"`
	DurationMs    int64      `dynamodbav:"duration_ms"`
	Hidden        bool       `dynamodbav:"hidden"`
}

// eventItem は、出来事の項目を表す。
type eventItem struct {
	Type      string     `dynamodbav:"type"`
	Succeeded *bool      `dynamodbav:"succeeded"`
	Answer    answerItem `dynamodbav:"answer"`
	Goal      string     `dynamodbav:"goal"`
}

// answerItem は、ask への回答の項目を表す。
type answerItem struct {
	Option *int   `dynamodbav:"option"`
	Text   string `dynamodbav:"text"`
}

// actionItem は、操作の項目を表す。
type actionItem struct {
	Type      string         `dynamodbav:"type"`
	Operation *operationItem `dynamodbav:"operation"`
	Confirm   bool           `dynamodbav:"confirm"`
	Targets   []int          `dynamodbav:"targets"`
	Label     string         `dynamodbav:"label"`
	Message   string         `dynamodbav:"message"`
	Options   []optionItem   `dynamodbav:"options,omitempty"`
	Outcome   string         `dynamodbav:"outcome"`
	Reason    string         `dynamodbav:"reason"`
}

// operationItem は、annai がページに対して実行する操作の項目を表す。
type operationItem struct {
	Kind   string `dynamodbav:"kind"`
	Target *int   `dynamodbav:"target"`
	Value  string `dynamodbav:"value"`
}

// optionItem は、質問の選択肢の項目を表す。
type optionItem struct {
	Label       string `dynamodbav:"label"`
	Description string `dynamodbav:"description"`
}

// Get は、id の Run を返す。
func (r *RunRepository) Get(ctx context.Context, id run.ID) (*run.Run, error) {
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(r.runsTable),
		Key:            map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: string(id)}},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, newOpError("GetItem", r.runsTable, err)
	}
	if out.Item == nil {
		return nil, fmt.Errorf("get run %s: %w", id, run.ErrNotFound)
	}
	var item runItem
	if err := attributevalue.UnmarshalMap(out.Item, &item); err != nil {
		return nil, &CorruptItemError{Table: r.runsTable, Key: string(id), cause: err.Error()}
	}
	steps, err := r.querySteps(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(steps) != item.Steps {
		return nil, &CorruptItemError{Table: r.stepsTable, Key: string(id), cause: fmt.Sprintf("%d steps, want %d", len(steps), item.Steps)}
	}
	domainSteps, err := toSteps(steps)
	if err != nil {
		return nil, &CorruptItemError{Table: r.stepsTable, Key: string(id), cause: err.Error()}
	}
	rn, err := run.Restore(run.ID(item.ID), domainSteps, item.Version, time.UnixMilli(item.ExpiresAtMs))
	if err != nil {
		return nil, &CorruptItemError{Table: r.runsTable, Key: string(id), cause: err.Error()}
	}
	return rn, nil
}

// querySteps は、id の Run のステップの項目を、番号の昇順に返す。
func (r *RunRepository) querySteps(ctx context.Context, id run.ID) ([]stepItem, error) {
	in := &dynamodb.QueryInput{
		TableName:                aws.String(r.stepsTable),
		KeyConditionExpression:   aws.String("#run = :run"),
		ExpressionAttributeNames: map[string]string{"#run": stepRunIDAttribute},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":run": &types.AttributeValueMemberS{Value: string(id)},
		},
		ConsistentRead: aws.Bool(true),
	}
	var items []stepItem
	paginator := dynamodb.NewQueryPaginator(r.client, in)
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, newOpError("Query", r.stepsTable, err)
		}
		var got []stepItem
		if err := attributevalue.UnmarshalListOfMaps(page.Items, &got); err != nil {
			return nil, &CorruptItemError{Table: r.stepsTable, Key: string(id), cause: err.Error()}
		}
		items = append(items, got...)
	}
	return items, nil
}

// Save は、バージョンを1つ上げて Run を保存する。
// Run の項目とすべてのステップの項目を1回のトランザクションで書き込み、ステップの有効期限を Run と同じ時刻にする。
func (r *RunRepository) Save(ctx context.Context, rn *run.Run) error {
	item := fromRun(rn)
	item.Version = rn.Version() + 1
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return newOpError("MarshalMap", r.runsTable, err)
	}
	put := &types.Put{TableName: aws.String(r.runsTable), Item: av}
	if rn.Version() == 0 {
		put.ConditionExpression = aws.String("attribute_not_exists(id)")
	} else {
		put.ConditionExpression = aws.String("version = :v")
		put.ExpressionAttributeValues = map[string]types.AttributeValue{":v": &types.AttributeValueMemberN{Value: strconv.Itoa(rn.Version())}}
	}
	writes := []types.TransactWriteItem{{Put: put}}
	for i, s := range rn.Steps() {
		stepAV, err := attributevalue.MarshalMap(fromStep(rn, i+1, s))
		if err != nil {
			return newOpError("MarshalMap", r.stepsTable, err)
		}
		writes = append(writes, types.TransactWriteItem{Put: &types.Put{TableName: aws.String(r.stepsTable), Item: stepAV}})
	}
	if _, err := r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: writes}); err != nil {
		if isRunConditionFailed(err) {
			return fmt.Errorf("save run %s: %w", rn.ID(), run.ErrConflict)
		}
		return newOpError("TransactWriteItems", r.runsTable, err)
	}
	return nil
}

// isRunConditionFailed は、err が、トランザクションの最初の書き込み（Run の項目）の条件に合わなかったことを表すかを返す。
func isRunConditionFailed(err error) bool {
	canceled, ok := errors.AsType[*types.TransactionCanceledException](err)
	if !ok || len(canceled.CancellationReasons) == 0 {
		return false
	}
	return aws.ToString(canceled.CancellationReasons[0].Code) == "ConditionalCheckFailed"
}

// fromRun は、Run から runItem を生成する。
func fromRun(rn *run.Run) runItem {
	return runItem{
		ID: string(rn.ID()), Steps: len(rn.Steps()),
		ExpiresAt: ttlSeconds(rn.ExpiresAt()), ExpiresAtMs: rn.ExpiresAt().UnixMilli(),
	}
}

// fromStep は、Run rn の番号 number のステップ s から stepItem を生成する。
func fromStep(rn *run.Run, number int, s run.Step) stepItem {
	d := s.Decision()
	return stepItem{
		RunID: string(rn.ID()), Number: number, ExpiresAt: ttlSeconds(rn.ExpiresAt()),
		Base: s.Base(), Event: fromEvent(s.Event()),
		URL: s.URL(), Title: s.Title(), Format: s.Format(), TargetTexts: s.TargetTexts(),
		Action: fromAction(d.Action), PreviousDone: d.PreviousDone,
		Note: d.Note, Model: d.Model, Effort: d.Effort, PromptVersion: d.PromptVersion,
		InputTokens: d.InputTokens, OutputTokens: d.OutputTokens, DurationMs: d.Duration.Milliseconds(),
		Hidden: s.Hidden(),
	}
}

// fromEvent は、Event から eventItem を生成する。
func fromEvent(e run.Event) eventItem {
	item := eventItem{Type: string(e.Type()), Goal: e.Goal(), Answer: answerItem{Text: e.Answer().Text()}}
	if e.Type() == run.Operated {
		item.Succeeded = new(e.Succeeded())
	}
	if i, ok := e.Answer().Option(); ok {
		item.Answer.Option = &i
	}
	return item
}

// fromAction は、Action から actionItem を生成する。
func fromAction(a run.Action) actionItem {
	options := make([]optionItem, 0, len(a.Options()))
	for _, o := range a.Options() {
		options = append(options, optionItem{Label: o.Label, Description: o.Description})
	}
	item := actionItem{
		Type: string(a.Type()), Targets: a.Targets(), Label: a.Label(), Message: a.Message(), Options: options,
		Outcome: string(a.Outcome()), Reason: string(a.Reason()), Confirm: a.Confirm(),
	}
	if op, ok := a.Operation(); ok {
		item.Operation = &operationItem{Kind: string(op.Kind()), Value: op.Value()}
		if t, ok := op.Target(); ok {
			item.Operation.Target = &t
		}
	}
	return item
}

// toSteps は、ステップの項目を domain のコンストラクタに通して Step の並びを生成する。
func toSteps(stepItems []stepItem) ([]run.Step, error) {
	steps := make([]run.Step, 0, len(stepItems))
	for i, s := range stepItems {
		if s.Number != i+1 {
			return nil, fmt.Errorf("step number %d at %d", s.Number, i+1)
		}
		step, err := toStep(s)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", s.Number, err)
		}
		steps = append(steps, step)
	}
	return steps, nil
}

// toStep は、項目を domain のコンストラクタに通して Step を生成する。
func toStep(s stepItem) (run.Step, error) {
	action, err := toAction(s.Action)
	if err != nil {
		return run.Step{}, fmt.Errorf("action: %w", err)
	}
	event, err := toEvent(s.Event)
	if err != nil {
		return run.Step{}, fmt.Errorf("event: %w", err)
	}
	decision := run.Decision{
		Action: action, PreviousDone: s.PreviousDone, Note: s.Note, Model: s.Model, Effort: s.Effort, PromptVersion: s.PromptVersion,
		InputTokens: s.InputTokens, OutputTokens: s.OutputTokens, Duration: time.Duration(s.DurationMs) * time.Millisecond,
	}
	return run.RestoreStep(run.StoredStep{
		Base: s.Base, Event: event, URL: s.URL, Title: s.Title, Format: s.Format, TargetTexts: s.TargetTexts,
		Decision: decision, Hidden: s.Hidden,
	})
}

// toAction は、項目を domain のコンストラクタに通して Action を生成する。
func toAction(a actionItem) (run.Action, error) {
	options := make([]run.Option, 0, len(a.Options))
	for _, o := range a.Options {
		options = append(options, run.Option{Label: o.Label, Description: o.Description})
	}
	spec := run.ActionSpec{
		Type: run.ActionType(a.Type), Targets: a.Targets, Label: a.Label, Message: a.Message, Options: options,
		Outcome: run.Outcome(a.Outcome), Reason: run.Reason(a.Reason), Confirm: a.Confirm,
	}
	if a.Operation != nil {
		spec.Operation = &run.OperationSpec{Kind: run.OperationKind(a.Operation.Kind), Target: a.Operation.Target, Value: a.Operation.Value}
	}
	return run.NewAction(spec)
}

// toEvent は、項目を domain のコンストラクタに通して Event を生成する。
func toEvent(e eventItem) (run.Event, error) {
	answer, err := toAnswer(e.Answer)
	if err != nil {
		return run.Event{}, fmt.Errorf("answer: %w", err)
	}
	return run.NewEvent(run.EventSpec{Type: run.EventType(e.Type), Succeeded: e.Succeeded, Answer: answer, Goal: e.Goal})
}

// toAnswer は、項目を domain のコンストラクタに通して Answer を生成する。
func toAnswer(a answerItem) (run.Answer, error) {
	switch {
	case a.Option != nil:
		return run.NewOptionAnswer(*a.Option)
	case a.Text != "":
		return run.NewTextAnswer(a.Text)
	default:
		return run.Answer{}, nil
	}
}
