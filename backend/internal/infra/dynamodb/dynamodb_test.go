package dynamodb_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/idempotency"
	ddb "github.com/RIKU-SEINO/annai/backend/internal/infra/dynamodb"
)

// newClient は、DynamoDB Local にテスト用のテーブルを作成し、クライアントとテーブルの名前を返す。
func newClient(t *testing.T) (*dynamodb.Client, ddb.Tables) {
	t.Helper()
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("DYNAMODB_ENDPOINT がないため、スキップする（bin/dev の中で実行する）")
	}
	ctx := context.Background()
	client, err := ddb.NewClient(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	tables := ddb.Tables{Runs: "runs-" + suffix, Steps: "steps-" + suffix, Idempotency: "idem-" + suffix}
	if err := ddb.CreateTables(ctx, client, tables); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, name := range []string{tables.Runs, tables.Steps, tables.Idempotency} {
			_, _ = client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: aws.String(name)})
		}
	})
	return client, tables
}

// now は、テストで使う時刻を表す。
// 過去の時刻だと、DynamoDB Local の TTL がテストの途中で項目を削除するため、未来の時刻にする。
var now = time.Now().UTC().Truncate(time.Millisecond).Add(24 * time.Hour)

// testPage は、インデックス 3 と 7 の要素がある Page を返す。
func testPage(t *testing.T) run.Page {
	t.Helper()
	p, err := run.NewPage("https://example.com/top", "会員トップ", "page-agent/1", "[3]<a >契約情報 />\n[7]<input >郵便番号 />")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// mustEvent は、spec の Event を返す。
func mustEvent(t *testing.T, spec run.EventSpec) run.Event {
	t.Helper()
	e, err := run.NewEvent(spec)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// mustAnswer は、newAnswer が生成した Answer を返す。
func mustAnswer(t *testing.T, newAnswer func() (run.Answer, error)) run.Answer {
	t.Helper()
	a, err := newAnswer()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// mustDecision は、spec の操作を持つ Decision を返す。
func mustDecision(t *testing.T, spec run.ActionSpec) run.Decision {
	t.Helper()
	a, err := run.NewAction(spec)
	if err != nil {
		t.Fatal(err)
	}
	return run.Decision{Action: a}
}

// addStep は、r に、ステップの番号 base の表示の後に起きた出来事 event と、判断 decision のステップを追加する。
func addStep(t *testing.T, r *run.Run, base int, event run.Event, decision run.Decision, at time.Time) {
	t.Helper()
	turn, err := r.NewTurn(base, event)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddStep(turn, testPage(t), decision, at); err != nil {
		t.Fatal(err)
	}
}

// clickDecision は、インデックス 3 の要素をクリックする Decision を返す。
func clickDecision(t *testing.T) run.Decision {
	t.Helper()
	return mustDecision(t, run.ActionSpec{
		Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: new(3)}, Label: "ここを押す", Message: "契約情報から変えられます",
	})
}

// newRun は、目的を受け取ってクリックを判断したステップを1つ持つ、まだ保存していない Run を返す。
func newRun(t *testing.T, id run.ID) *run.Run {
	t.Helper()
	r, err := run.Start(id, now)
	if err != nil {
		t.Fatal(err)
	}
	d := clickDecision(t)
	d.Note, d.Model, d.Effort, d.PromptVersion = "契約情報から変える", "m", "medium", "navigator/8"
	d.InputTokens, d.OutputTokens, d.Duration = 10, 5, 1500*time.Millisecond
	addStep(t, r, 0, mustEvent(t, run.EventSpec{Type: run.GoalEvent, Goal: "送付先を変えたい"}), d, now)
	return r
}

// mustSave は、r を保存し、保存した Run を読み込んで返す。
func mustSave(t *testing.T, repo *ddb.RunRepository, r *run.Run) *run.Run {
	t.Helper()
	if err := repo.Save(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(context.Background(), r.ID())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// queryStepItems は、steps テーブルから、Run id のステップの項目を直接読み込んで返す。
func queryStepItems(t *testing.T, client *dynamodb.Client, table string, id run.ID) []map[string]types.AttributeValue {
	t.Helper()
	out, err := client.Query(context.Background(), &dynamodb.QueryInput{
		TableName:                 aws.String(table),
		KeyConditionExpression:    aws.String("run_id = :id"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":id": &types.AttributeValueMemberS{Value: string(id)}},
		ConsistentRead:            aws.Bool(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Items
}

// numberAttribute は、item の数値の属性 name の文字列を返す。
func numberAttribute(t *testing.T, item map[string]types.AttributeValue, name string) string {
	t.Helper()
	n, ok := item[name].(*types.AttributeValueMemberN)
	if !ok {
		t.Fatalf("%s = %#v", name, item[name])
	}
	return n.Value
}

func TestRunRepository(t *testing.T) {
	// arrange
	client, tables := newClient(t)
	repo := ddb.NewRunRepository(client, tables.Runs, tables.Steps)
	ctx := context.Background()

	t.Run("すべての種類の出来事と操作を持つRunを保存して読み込むとき、同じステップと1つ上のバージョンと同じ有効期限を返す", func(t *testing.T) {
		// arrange
		r := newRun(t, "run-round-trip")
		request := mustDecision(t, run.ActionSpec{Type: run.Request, Targets: []int{3, 7}, Label: "ログインする", Message: "ログインしてください"})
		addStep(t, r, 1, mustEvent(t, run.EventSpec{Type: run.Operated, Succeeded: new(true)}), request, now)
		// ステップ 2 を表示されなかったステップにする。
		addStep(t, r, 1, mustEvent(t, run.EventSpec{Type: run.Changed}), mustDecision(t, run.ActionSpec{Type: run.Request, Targets: []int{7}, Message: "郵便番号を入れてください"}), now)
		ask := mustDecision(t, run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: []run.Option{{Label: "契約者の住所", Description: "契約書の宛先"}, {Label: "請求書の送付先"}}})
		ask.PreviousDone = new(true)
		addStep(t, r, 3, mustEvent(t, run.EventSpec{Type: run.Completed}), ask, now)
		input := mustDecision(t, run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Input, Target: new(7), Value: "1000001"}, Label: "郵便番号を入れる", Message: "郵便番号を入れます"})
		addStep(t, r, 4, mustEvent(t, run.EventSpec{Type: run.Answered, Answer: mustAnswer(t, func() (run.Answer, error) { return run.NewOptionAnswer(1) })}), input, now)
		back := mustDecision(t, run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Back}, Label: "戻る", Message: "前のページに戻ります"})
		addStep(t, r, 5, mustEvent(t, run.EventSpec{Type: run.Operated, Succeeded: new(false)}), back, now)
		addStep(t, r, 6, mustEvent(t, run.EventSpec{Type: run.Cancelled}), mustDecision(t, run.ActionSpec{Type: run.Request, Message: "届いた確認コードを入れてください"}), now)
		addStep(t, r, 7, mustEvent(t, run.EventSpec{Type: run.Skipped}), mustDecision(t, run.ActionSpec{Type: run.Ask, Message: "どれですか", Options: []run.Option{{Label: "A"}, {Label: "B"}}}), now)
		partial := mustDecision(t, run.ActionSpec{Type: run.Finish, Outcome: run.PartiallyAchieved, Reason: run.ReasonUnknown, Message: "一部のみ変えました"})
		addStep(t, r, 8, mustEvent(t, run.EventSpec{Type: run.Answered, Answer: mustAnswer(t, func() (run.Answer, error) { return run.NewTextAnswer("両方") })}), partial, now)
		forward := mustDecision(t, run.ActionSpec{Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Forward}, Label: "進む", Message: "次のページに進みます"})
		addStep(t, r, 9, mustEvent(t, run.EventSpec{Type: run.GoalEvent, Goal: "電話番号も変えたい"}), forward, now)
		unachievable := mustDecision(t, run.ActionSpec{Type: run.Finish, Outcome: run.Unachievable, Reason: run.ReasonNotOffered, Message: "電話でのみ受け付けています"})
		addStep(t, r, 10, mustEvent(t, run.EventSpec{Type: run.Changed}), unachievable, now.Add(time.Minute))

		// act
		got := mustSave(t, repo, r)

		// assert
		if got.Version() != 1 || !got.ExpiresAt().Equal(r.ExpiresAt()) {
			t.Fatalf("version = %d, ExpiresAt = %v, want 1, %v", got.Version(), got.ExpiresAt(), r.ExpiresAt())
		}
		if gotSteps, want := got.Steps(), r.Steps(); !reflect.DeepEqual(gotSteps, want) {
			t.Fatalf("steps =\n%+v\nwant\n%+v", gotSteps, want)
		}
		if !got.Steps()[1].Hidden() || got.Steps()[3].Decision().PreviousDone == nil {
			t.Fatal("hidden か previous_done が、保存する前の値と一致していない")
		}
	})

	t.Run("確認してから実行するoperateを保存して読み込むとき、確認の指定を保持したステップを返す", func(t *testing.T) {
		// arrange
		r := newRun(t, "run-confirm")
		confirm := mustDecision(t, run.ActionSpec{
			Type: run.Operate, Operation: &run.OperationSpec{Kind: run.Click, Target: new(3)}, Confirm: true, Label: "「申し込む」を押す", Message: "申し込みを確定します",
		})
		addStep(t, r, 1, mustEvent(t, run.EventSpec{Type: run.Operated, Succeeded: new(true)}), confirm, now)

		// act
		got := mustSave(t, repo, r)

		// assert
		steps := got.Steps()
		if len(steps) != 2 || steps[0].Decision().Action.Confirm() || !steps[1].Decision().Action.Confirm() {
			t.Fatalf("steps = %+v", steps)
		}
	})

	t.Run("読み込んだRunにステップを追加して保存するとき、前のステップのhiddenを更新する", func(t *testing.T) {
		// arrange
		r := newRun(t, "run-hidden")
		addStep(t, r, 1, mustEvent(t, run.EventSpec{Type: run.Operated, Succeeded: new(true)}), clickDecision(t), now)
		loaded := mustSave(t, repo, r)
		addStep(t, loaded, 1, mustEvent(t, run.EventSpec{Type: run.Changed}), clickDecision(t), now)

		// act
		got := mustSave(t, repo, loaded)

		// assert
		steps := got.Steps()
		if got.Version() != 2 || len(steps) != 3 || steps[0].Hidden() || !steps[1].Hidden() || steps[2].Hidden() {
			t.Fatalf("version = %d, steps = %+v", got.Version(), steps)
		}
	})

	t.Run("有効期限を延長して保存するとき、すべてのステップのexpires_atをRunのexpires_atと同じ値にする", func(t *testing.T) {
		// arrange
		loaded := mustSave(t, repo, newRun(t, "run-step-ttl"))
		addStep(t, loaded, 1, mustEvent(t, run.EventSpec{Type: run.Operated, Succeeded: new(true)}), clickDecision(t), now.Add(10*time.Minute+500*time.Millisecond))
		if err := repo.Save(ctx, loaded); err != nil {
			t.Fatal(err)
		}

		// act
		stepItems := queryStepItems(t, client, tables.Steps, "run-step-ttl")

		// assert
		out, err := client.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(tables.Runs),
			Key:       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: "run-step-ttl"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := numberAttribute(t, out.Item, "expires_at")
		if want != strconv.FormatInt(loaded.ExpiresAt().Unix()+1, 10) {
			t.Fatalf("runs の expires_at = %s, Run の有効期限 = %v", want, loaded.ExpiresAt())
		}
		if len(stepItems) != 2 {
			t.Fatalf("steps = %d", len(stepItems))
		}
		for i, item := range stepItems {
			if got := numberAttribute(t, item, "expires_at"); got != want {
				t.Fatalf("ステップ %d の expires_at = %s, want %s", i+1, got, want)
			}
		}
	})

	t.Run("Runを保存するとき、画面の構造をステップの項目に保存しない", func(t *testing.T) {
		// arrange
		if err := repo.Save(ctx, newRun(t, "run-no-content")); err != nil {
			t.Fatal(err)
		}

		// act
		stepItems := queryStepItems(t, client, tables.Steps, "run-no-content")

		// assert
		if len(stepItems) != 1 {
			t.Fatalf("steps = %d", len(stepItems))
		}
		if _, found := stepItems[0]["content"]; found {
			t.Fatal("画面の構造が保存されている")
		}
	})

	t.Run("存在しないRunを読み込むとき、ErrNotFoundを返す", func(t *testing.T) {
		// act
		_, err := repo.Get(ctx, "unknown")

		// assert
		if !errors.Is(err, run.ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("読み込んだ後に別の更新があったとき、ErrConflictを返す", func(t *testing.T) {
		// arrange
		mustSave(t, repo, newRun(t, "run-conflict"))
		a, err := repo.Get(ctx, "run-conflict")
		if err != nil {
			t.Fatal(err)
		}
		b, err := repo.Get(ctx, "run-conflict")
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, a); err != nil {
			t.Fatal(err)
		}

		// act
		err = repo.Save(ctx, b)

		// assert
		if !errors.Is(err, run.ErrConflict) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("同じIDの新しいRunを保存するとき、ErrConflictを返す", func(t *testing.T) {
		// arrange
		mustSave(t, repo, newRun(t, "run-duplicate"))

		// act
		err := repo.Save(ctx, newRun(t, "run-duplicate"))

		// assert
		if !errors.Is(err, run.ErrConflict) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("stepsテーブルのステップの数がrunsテーブルの記録と一致しないとき、キーを保持するCorruptItemErrorを返す", func(t *testing.T) {
		// arrange
		if err := repo.Save(ctx, newRun(t, "run-missing-step")); err != nil {
			t.Fatal(err)
		}
		_, err := client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
			TableName: aws.String(tables.Steps),
			Key: map[string]types.AttributeValue{
				"run_id": &types.AttributeValueMemberS{Value: "run-missing-step"},
				"step":   &types.AttributeValueMemberN{Value: "1"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		// act
		_, err = repo.Get(ctx, "run-missing-step")

		// assert
		corrupt, ok := errors.AsType[*ddb.CorruptItemError](err)
		if !ok || corrupt.Key != "run-missing-step" || corrupt.Table != tables.Steps {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("保存したステップの項目がルールに合わないとき、キーを保持するCorruptItemErrorを返す", func(t *testing.T) {
		// arrange
		if err := repo.Save(ctx, newRun(t, "run-corrupt-step")); err != nil {
			t.Fatal(err)
		}
		_, err := client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
			TableName: aws.String(tables.Steps),
			Key: map[string]types.AttributeValue{
				"run_id": &types.AttributeValueMemberS{Value: "run-corrupt-step"},
				"step":   &types.AttributeValueMemberN{Value: "1"},
			},
			UpdateExpression:          aws.String("SET #action.#type = :type"),
			ExpressionAttributeNames:  map[string]string{"#action": "action", "#type": "type"},
			ExpressionAttributeValues: map[string]types.AttributeValue{":type": &types.AttributeValueMemberS{Value: "explain"}},
		})
		if err != nil {
			t.Fatal(err)
		}

		// act
		_, err = repo.Get(ctx, "run-corrupt-step")

		// assert
		corrupt, ok := errors.AsType[*ddb.CorruptItemError](err)
		if !ok || corrupt.Key != "run-corrupt-step" || corrupt.Table != tables.Steps {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("有効期限に1秒未満の端数があるとき、expires_atを秒に切り上げて保存する", func(t *testing.T) {
		// arrange
		expiresAt := now.Add(time.Hour).Truncate(time.Second).Add(500 * time.Millisecond)
		r, err := run.Restore("run-ttl", nil, 0, expiresAt)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, r); err != nil {
			t.Fatal(err)
		}

		// act
		out, err := client.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(tables.Runs),
			Key:       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: "run-ttl"}},
		})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		if got, want := numberAttribute(t, out.Item, "expires_at"), strconv.FormatInt(expiresAt.Unix()+1, 10); got != want {
			t.Fatalf("expires_at = %s, want %s", got, want)
		}
	})
}

func TestIdempotencyStore(t *testing.T) {
	// arrange
	client, tables := newClient(t)
	store := ddb.NewIdempotencyStore(client, tables.Idempotency)
	ctx := context.Background()
	lock := idempotency.Lock{Token: "t1", Until: now.Add(time.Minute)}
	resp := idempotency.Response{Status: 200, ContentType: "application/json", Body: []byte(`{"ok":true}`)}
	mustBegin := func(t *testing.T, key string) {
		t.Helper()
		if got, err := store.Begin(ctx, key, "h1", lock, now); err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	}
	mustComplete := func(t *testing.T, key string) {
		t.Helper()
		mustBegin(t, key)
		if err := store.Complete(ctx, key, lock.Token, resp, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// takeOver は、key のロックの有効期限を過ぎた状態にし、別の token "t2" でロックを再取得する。
	takeOver := func(t *testing.T, key string) {
		t.Helper()
		mustBegin(t, key)
		next := idempotency.Lock{Token: "t2", Until: lock.Until.Add(time.Minute)}
		if got, err := store.Begin(ctx, key, "h1", next, lock.Until); err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	}

	t.Run("初めてのキーのとき、Startedを返す", func(t *testing.T) {
		// act
		got, err := store.Begin(ctx, "k-first", "h1", lock, now)

		// assert
		if err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("処理中のキーのとき、InProgressを返す", func(t *testing.T) {
		// arrange
		mustBegin(t, "k-progress")

		// act
		got, err := store.Begin(ctx, "k-progress", "h1", lock, now)

		// assert
		if err != nil || got.State != idempotency.InProgress {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("本文が違うとき、Mismatchを返す", func(t *testing.T) {
		// arrange
		mustBegin(t, "k-mismatch")

		// act
		got, err := store.Begin(ctx, "k-mismatch", "h2", lock, now)

		// assert
		if err != nil || got.State != idempotency.Mismatch {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("ロックの有効期限が過ぎたとき、Startedを返す", func(t *testing.T) {
		// arrange
		mustBegin(t, "k-lock-expired")

		// act
		got, err := store.Begin(ctx, "k-lock-expired", "h1", idempotency.Lock{Token: "t2", Until: lock.Until.Add(time.Minute)}, lock.Until)

		// assert
		if err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("返答を保存済みのとき、保存した返答を返す", func(t *testing.T) {
		// arrange
		mustComplete(t, "k-replay")

		// act
		got, err := store.Begin(ctx, "k-replay", "h1", lock, now)

		// assert
		if err != nil || got.State != idempotency.Replay || string(got.Response.Body) != `{"ok":true}` || got.Response.Status != 200 || got.Response.ContentType != "application/json" {
			t.Fatalf("got = %+v, err = %v", got, err)
		}
	})

	t.Run("保存した返答の有効期限が過ぎたとき、Startedを返す", func(t *testing.T) {
		// arrange
		mustComplete(t, "k-response-expired")

		// act
		got, err := store.Begin(ctx, "k-response-expired", "h1", idempotency.Lock{Token: "t2", Until: now.Add(time.Hour + time.Minute)}, now.Add(time.Hour))

		// assert
		if err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("失敗してロックを解放したとき、再度Startedを返す", func(t *testing.T) {
		// arrange
		mustBegin(t, "k-release")
		if err := store.Release(ctx, "k-release", lock.Token); err != nil {
			t.Fatal(err)
		}

		// act
		got, err := store.Begin(ctx, "k-release", "h1", lock, now)

		// assert
		if err != nil || got.State != idempotency.Started {
			t.Fatalf("got = %v, err = %v", got.State, err)
		}
	})

	t.Run("返答を保存した後にロックを解放しようとしたとき、ErrLockLostを返し、保存した返答を保持する", func(t *testing.T) {
		// arrange
		mustComplete(t, "k-release-done")

		// act
		err := store.Release(ctx, "k-release-done", lock.Token)

		// assert
		got, beginErr := store.Begin(ctx, "k-release-done", "h1", lock, now)
		if !errors.Is(err, idempotency.ErrLockLost) || beginErr != nil || got.State != idempotency.Replay {
			t.Fatalf("err = %v, got = %v, beginErr = %v", err, got.State, beginErr)
		}
	})

	t.Run("ロックが別のリクエストに移ったとき、Completeは何も変えずにErrLockLostを返す", func(t *testing.T) {
		// arrange
		takeOver(t, "k-complete-lost")

		// act
		err := store.Complete(ctx, "k-complete-lost", lock.Token, resp, now.Add(time.Hour))

		// assert
		got, beginErr := store.Begin(ctx, "k-complete-lost", "h1", lock, lock.Until)
		if !errors.Is(err, idempotency.ErrLockLost) || beginErr != nil || got.State != idempotency.InProgress {
			t.Fatalf("err = %v, got = %v, beginErr = %v", err, got.State, beginErr)
		}
	})

	t.Run("ロックが別のリクエストに移ったとき、Releaseは何も削除せずにErrLockLostを返す", func(t *testing.T) {
		// arrange
		takeOver(t, "k-release-lost")

		// act
		err := store.Release(ctx, "k-release-lost", lock.Token)

		// assert
		got, beginErr := store.Begin(ctx, "k-release-lost", "h1", lock, lock.Until)
		if !errors.Is(err, idempotency.ErrLockLost) || beginErr != nil || got.State != idempotency.InProgress {
			t.Fatalf("err = %v, got = %v, beginErr = %v", err, got.State, beginErr)
		}
	})

	t.Run("項目が削除されているとき、Completeは返答のみの項目を作成せずにErrLockLostを返す", func(t *testing.T) {
		// act
		err := store.Complete(ctx, "k-complete-missing", lock.Token, resp, now.Add(time.Hour))

		// assert
		got, beginErr := store.Begin(ctx, "k-complete-missing", "h1", lock, now)
		if !errors.Is(err, idempotency.ErrLockLost) || beginErr != nil || got.State != idempotency.Started {
			t.Fatalf("err = %v, got = %v, beginErr = %v", err, got.State, beginErr)
		}
	})
}

func TestCreateTables(t *testing.T) {
	t.Run("すでにテーブルがあるとき、エラーにせずTTLを有効にする", func(t *testing.T) {
		// arrange
		client, tables := newClient(t)

		// act
		err := ddb.CreateTables(context.Background(), client, tables)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{tables.Runs, tables.Steps, tables.Idempotency} {
			out, err := client.DescribeTimeToLive(context.Background(), &dynamodb.DescribeTimeToLiveInput{TableName: aws.String(name)})
			if err != nil || out.TimeToLiveDescription.TimeToLiveStatus != types.TimeToLiveStatusEnabled {
				t.Fatalf("%s の TTL = %+v, err = %v", name, out, err)
			}
		}
	})

	t.Run("テーブルを作成するとき、stepsテーブルの主キーを文字列のrun_idと数値のstepの複合キーにする", func(t *testing.T) {
		// arrange
		client, tables := newClient(t)

		// act
		out, err := client.DescribeTable(context.Background(), &dynamodb.DescribeTableInput{TableName: aws.String(tables.Steps)})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		keys := out.Table.KeySchema
		if len(keys) != 2 || aws.ToString(keys[0].AttributeName) != "run_id" || keys[0].KeyType != types.KeyTypeHash ||
			aws.ToString(keys[1].AttributeName) != "step" || keys[1].KeyType != types.KeyTypeRange {
			t.Fatalf("KeySchema = %+v", keys)
		}
		attrTypes := map[string]types.ScalarAttributeType{}
		for _, d := range out.Table.AttributeDefinitions {
			attrTypes[aws.ToString(d.AttributeName)] = d.AttributeType
		}
		if attrTypes["run_id"] != types.ScalarAttributeTypeS || attrTypes["step"] != types.ScalarAttributeTypeN {
			t.Fatalf("AttributeDefinitions = %+v", out.Table.AttributeDefinitions)
		}
	})
}
