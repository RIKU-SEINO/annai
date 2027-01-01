package dynamodb

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// RunRepository は、run.Repository を DynamoDB で実装する。
type RunRepository struct {
	client *dynamodb.Client
	table  string
}

var _ run.Repository = (*RunRepository)(nil)

// NewRunRepository は、RunRepository を生成する。
func NewRunRepository(client *dynamodb.Client, table string) *RunRepository {
	return &RunRepository{client: client, table: table}
}

// runItem は、Run の項目を表す。
type runItem struct {
	ID        string     `dynamodbav:"id"`
	Goal      string     `dynamodbav:"goal"`
	Steps     []stepItem `dynamodbav:"steps"`
	Version   int        `dynamodbav:"version"`
	ExpiresAt int64      `dynamodbav:"expires_at"`
	// ExpiresAtMs は、有効期限をミリ秒で表す。
	// TTL の属性は秒単位のため、読み込むときの検証にはこちらを使う。
	ExpiresAtMs int64 `dynamodbav:"expires_at_ms"`
}

// stepItem は、ステップの項目を表す。
type stepItem struct {
	URL           string     `dynamodbav:"url"`
	Title         string     `dynamodbav:"title"`
	Format        string     `dynamodbav:"format"`
	TargetText    string     `dynamodbav:"target_text"`
	Action        actionItem `dynamodbav:"action"`
	Note          string     `dynamodbav:"note"`
	Model         string     `dynamodbav:"model"`
	Effort        string     `dynamodbav:"effort"`
	PromptVersion string     `dynamodbav:"prompt_version"`
	InputTokens   int        `dynamodbav:"input_tokens"`
	OutputTokens  int        `dynamodbav:"output_tokens"`
	DurationMs    int64      `dynamodbav:"duration_ms"`
	Result        string     `dynamodbav:"result"`
	Answer        answerItem `dynamodbav:"answer"`
}

// answerItem は、ask への回答の項目を表す。
type answerItem struct {
	Option *int   `dynamodbav:"option"`
	Text   string `dynamodbav:"text"`
}

// actionItem は、操作の項目を表す。
type actionItem struct {
	Type    string       `dynamodbav:"type"`
	Target  *int         `dynamodbav:"target"`
	Value   string       `dynamodbav:"value"`
	Label   string       `dynamodbav:"label"`
	Message string       `dynamodbav:"message"`
	Options []optionItem `dynamodbav:"options,omitempty"`
}

// optionItem は、質問の選択肢の項目を表す。
type optionItem struct {
	Label       string `dynamodbav:"label"`
	Description string `dynamodbav:"description"`
}

// Get は、id の Run を返す。
func (r *RunRepository) Get(ctx context.Context, id run.ID) (*run.Run, error) {
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(r.table),
		Key:            map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: string(id)}},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, newOpError("GetItem", r.table, err)
	}
	if out.Item == nil {
		return nil, fmt.Errorf("get run %s: %w", id, run.ErrNotFound)
	}
	var item runItem
	if err := attributevalue.UnmarshalMap(out.Item, &item); err != nil {
		return nil, &CorruptItemError{Table: r.table, Key: string(id), cause: err.Error()}
	}
	rn, err := toRun(item)
	if err != nil {
		return nil, &CorruptItemError{Table: r.table, Key: string(id), cause: err.Error()}
	}
	return rn, nil
}

// Save は、バージョンを1つ上げて Run を保存する。
func (r *RunRepository) Save(ctx context.Context, rn *run.Run) error {
	item := fromRun(rn)
	item.Version = rn.Version() + 1
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return newOpError("MarshalMap", r.table, err)
	}
	in := &dynamodb.PutItemInput{TableName: aws.String(r.table), Item: av}
	if rn.Version() == 0 {
		in.ConditionExpression = aws.String("attribute_not_exists(id)")
	} else {
		in.ConditionExpression = aws.String("version = :v")
		in.ExpressionAttributeValues = map[string]types.AttributeValue{":v": &types.AttributeValueMemberN{Value: strconv.Itoa(rn.Version())}}
	}
	if _, err := r.client.PutItem(ctx, in); err != nil {
		if isConditionFailed(err) {
			return fmt.Errorf("put run %s: %w", rn.ID(), run.ErrConflict)
		}
		return newOpError("PutItem", r.table, err)
	}
	return nil
}

// fromRun は、Run から runItem を生成する。
func fromRun(rn *run.Run) runItem {
	steps := rn.Steps()
	items := make([]stepItem, 0, len(steps))
	for _, s := range steps {
		d := s.Decision()
		a := d.Action
		var target *int
		if t, ok := a.Target(); ok {
			target = &t
		}
		options := make([]optionItem, 0, len(a.Options()))
		for _, o := range a.Options() {
			options = append(options, optionItem{Label: o.Label, Description: o.Description})
		}
		answer := answerItem{Text: s.Answer().Text()}
		if i, ok := s.Answer().Option(); ok {
			answer.Option = &i
		}
		items = append(items, stepItem{
			URL: s.URL(), Title: s.Title(), Format: s.Format(), TargetText: s.TargetText(),
			Action: actionItem{Type: string(a.Type()), Target: target, Value: a.Value(), Label: a.Label(), Message: a.Message(), Options: options},
			Note:   d.Note, Model: d.Model, Effort: d.Effort, PromptVersion: d.PromptVersion,
			InputTokens: d.InputTokens, OutputTokens: d.OutputTokens, DurationMs: d.Duration.Milliseconds(),
			Result: string(s.Result()), Answer: answer,
		})
	}
	return runItem{
		ID: string(rn.ID()), Goal: rn.Goal(), Steps: items,
		ExpiresAt: ttlSeconds(rn.ExpiresAt()), ExpiresAtMs: rn.ExpiresAt().UnixMilli(),
	}
}

// toRun は、項目を domain のコンストラクタに通して Run を生成する。
func toRun(item runItem) (*run.Run, error) {
	steps := make([]run.Step, 0, len(item.Steps))
	for i, s := range item.Steps {
		step, err := toStep(s)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i, err)
		}
		steps = append(steps, step)
	}
	rn, err := run.Restore(run.ID(item.ID), item.Goal, steps, item.Version, time.UnixMilli(item.ExpiresAtMs))
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	return rn, nil
}

// toStep は、項目を domain のコンストラクタに通して Step を生成する。
func toStep(s stepItem) (run.Step, error) {
	a := s.Action
	options := make([]run.Option, 0, len(a.Options))
	for _, o := range a.Options {
		options = append(options, run.Option{Label: o.Label, Description: o.Description})
	}
	action, err := run.NewAction(run.ActionSpec{Type: run.ActionType(a.Type), Target: a.Target, Value: a.Value, Label: a.Label, Message: a.Message, Options: options})
	if err != nil {
		return run.Step{}, fmt.Errorf("action: %w", err)
	}
	answer, err := toAnswer(s.Answer)
	if err != nil {
		return run.Step{}, fmt.Errorf("answer: %w", err)
	}
	decision := run.Decision{
		Action: action, Note: s.Note, Model: s.Model, Effort: s.Effort, PromptVersion: s.PromptVersion,
		InputTokens: s.InputTokens, OutputTokens: s.OutputTokens, Duration: time.Duration(s.DurationMs) * time.Millisecond,
	}
	return run.RestoreStep(run.StoredStep{
		URL: s.URL, Title: s.Title, Format: s.Format, TargetText: s.TargetText,
		Decision: decision, Result: run.StepResult(s.Result), Answer: answer,
	})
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
