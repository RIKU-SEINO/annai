package dynamodb_test

import (
	"context"
	"errors"
	"os"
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
func newClient(t *testing.T) (*dynamodb.Client, string, string) {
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
	runs, idem := "runs-"+suffix, "idem-"+suffix
	if err := ddb.CreateTables(ctx, client, runs, idem); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, name := range []string{runs, idem} {
			_, _ = client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: aws.String(name)})
		}
	})
	return client, runs, idem
}

// now は、テストで使う時刻を表す。
// 過去の時刻だと、DynamoDB Local の TTL がテストの途中で項目を削除するため、未来の時刻にする。
var now = time.Now().UTC().Truncate(time.Millisecond).Add(24 * time.Hour)

// newRun は、ステップを1つ保持する、まだ保存していない Run を返す。
func newRun(t *testing.T, id run.ID) *run.Run {
	t.Helper()
	r, err := run.Start(id, "送付先を変えたい", now)
	if err != nil {
		t.Fatal(err)
	}
	target := 3
	a, err := run.NewAction(run.ActionSpec{Type: run.Click, Target: &target, Label: "ここを押す", Message: "契約情報から変えられます"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AddStep(testPage(t), run.Decision{Action: a, Model: "m", Effort: "medium", PromptVersion: "navigator/1", InputTokens: 10, Duration: 1500 * time.Millisecond}, now); err != nil {
		t.Fatal(err)
	}
	return r
}

// testPage は、インデックス 3 の要素がある Page を返す。
func testPage(t *testing.T) run.Page {
	t.Helper()
	p, err := run.NewPage("https://example.com/top", "会員トップ", "page-agent/1", "[3]<a >契約情報 />")
	if err != nil {
		t.Fatal(err)
	}
	return p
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

func TestRunRepository(t *testing.T) {
	// arrange
	client, runs, _ := newClient(t)
	repo := ddb.NewRunRepository(client, runs)
	ctx := context.Background()

	t.Run("保存したRunを読み込むとき、同じ値と1つ上のバージョンを返す", func(t *testing.T) {
		// arrange
		r := newRun(t, "run-read")

		// act
		got := mustSave(t, repo, r)

		// assert
		if got.Version() != 1 || got.Goal() != "送付先を変えたい" || len(got.Steps()) != 1 {
			t.Fatalf("got = v%d %q %d", got.Version(), got.Goal(), len(got.Steps()))
		}
		d := got.Steps()[0].Decision()
		if target, _ := d.Action.Target(); target != 3 || d.Duration != 1500*time.Millisecond || d.PromptVersion != "navigator/1" {
			t.Fatalf("decision = %+v", d)
		}
		if got.Steps()[0].Result() != "" || !got.ExpiresAt().Equal(r.ExpiresAt()) {
			t.Fatalf("Result = %q, ExpiresAt = %v, want %v", got.Steps()[0].Result(), got.ExpiresAt(), r.ExpiresAt())
		}
		if s := got.Steps()[0]; s.URL() != "https://example.com/top" || s.Title() != "会員トップ" || s.TargetText() != "契約情報" {
			t.Fatalf("step = %+v", s)
		}
	})

	t.Run("Runを保存するとき、画面の構造を保存しない", func(t *testing.T) {
		// arrange
		r := newRun(t, "run-no-content")
		if err := repo.Save(ctx, r); err != nil {
			t.Fatal(err)
		}

		// act
		out, err := client.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(runs),
			Key:       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: "run-no-content"}},
		})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		steps, ok := out.Item["steps"].(*types.AttributeValueMemberL)
		if !ok || len(steps.Value) != 1 {
			t.Fatalf("steps = %#v", out.Item["steps"])
		}
		step, ok := steps.Value[0].(*types.AttributeValueMemberM)
		if !ok {
			t.Fatalf("step = %#v", steps.Value[0])
		}
		if _, found := step.Value["content"]; found {
			t.Fatal("画面の構造が保存されている")
		}
	})

	t.Run("読み込んだRunを更新して保存するとき、バージョンが上がり、結果と要素のインデックスのない操作も読み込める", func(t *testing.T) {
		// arrange
		r := mustSave(t, repo, newRun(t, "run-update"))
		if err := r.RecordResult(run.Done, run.Answer{}); err != nil {
			t.Fatal(err)
		}
		a, err := run.NewAction(run.ActionSpec{Type: run.Unable, Message: "電話でだけ受け付けています"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.AddStep(testPage(t), run.Decision{Action: a}, now); err != nil {
			t.Fatal(err)
		}

		// act
		got := mustSave(t, repo, r)

		// assert
		steps := got.Steps()
		if got.Version() != 2 || len(steps) != 2 || steps[0].Result() != run.Done {
			t.Fatalf("got = v%d, steps = %d", got.Version(), len(steps))
		}
		if _, ok := steps[1].Decision().Action.Target(); ok || steps[1].Decision().Action.Type() != run.Unable {
			t.Fatalf("2つ目の操作 = %+v", steps[1].Decision().Action)
		}
	})

	t.Run("要素のインデックスのないrequestとメモと失敗した結果を保存するとき、そのまま読み込める", func(t *testing.T) {
		// arrange
		r, err := run.Start("run-request-note", "送付先を変えたい", now)
		if err != nil {
			t.Fatal(err)
		}
		a, err := run.NewAction(run.ActionSpec{Type: run.Request, Message: "届いた確認コードを入れてください"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.AddStep(testPage(t), run.Decision{Action: a, Note: "確認コードはSMSで届く"}, now); err != nil {
			t.Fatal(err)
		}
		if err := r.RecordResult(run.Failed, run.Answer{}); err != nil {
			t.Fatal(err)
		}

		// act
		got := mustSave(t, repo, r)

		// assert
		step := got.Steps()[0]
		if step.Decision().Action.Type() != run.Request || step.Decision().Note != "確認コードはSMSで届く" || step.Result() != run.Failed {
			t.Fatalf("step = %+v", step)
		}
	})

	askTests := []struct {
		name   string
		id     run.ID
		answer func(t *testing.T) run.Answer
	}{
		{"askに選択肢の番号で回答したRunを保存するとき、選択肢と回答も読み込める", "run-ask-option", func(t *testing.T) run.Answer {
			a, err := run.NewOptionAnswer(1)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}},
		{"askに自由記述で回答したRunを保存するとき、選択肢と回答も読み込める", "run-ask-text", func(t *testing.T) run.Answer {
			a, err := run.NewTextAnswer("両方")
			if err != nil {
				t.Fatal(err)
			}
			return a
		}},
		{"askに回答がないRunを保存するとき、回答がないまま読み込める", "run-ask-none", func(*testing.T) run.Answer { return run.Answer{} }},
	}
	for _, tt := range askTests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			r, err := run.Start(tt.id, "送付先を変えたい", now)
			if err != nil {
				t.Fatal(err)
			}
			options := []run.Option{{Label: "契約者の住所", Description: "契約書の宛先"}, {Label: "請求書の送付先"}}
			a, err := run.NewAction(run.ActionSpec{Type: run.Ask, Message: "どちらですか", Options: options})
			if err != nil {
				t.Fatal(err)
			}
			if err := r.AddStep(testPage(t), run.Decision{Action: a}, now); err != nil {
				t.Fatal(err)
			}
			answer := tt.answer(t)
			if err := r.RecordResult(run.Done, answer); err != nil {
				t.Fatal(err)
			}

			// act
			got := mustSave(t, repo, r)

			// assert
			step := got.Steps()[0]
			if gotOptions := step.Decision().Action.Options(); len(gotOptions) != 2 || gotOptions[0] != options[0] || gotOptions[1] != options[1] {
				t.Fatalf("options = %+v", gotOptions)
			}
			if step.Answer() != answer {
				t.Fatalf("answer = %+v, want %+v", step.Answer(), answer)
			}
		})
	}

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

	t.Run("保存した項目がルールに合わないとき、キーを保持するCorruptItemErrorを返す", func(t *testing.T) {
		// arrange
		_, err := client.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: aws.String(runs),
			Item: map[string]types.AttributeValue{
				"id":            &types.AttributeValueMemberS{Value: "run-corrupt"},
				"goal":          &types.AttributeValueMemberS{Value: " "},
				"version":       &types.AttributeValueMemberN{Value: "1"},
				"expires_at_ms": &types.AttributeValueMemberN{Value: strconv.FormatInt(now.Add(time.Hour).UnixMilli(), 10)},
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		// act
		_, err = repo.Get(ctx, "run-corrupt")

		// assert
		corrupt, ok := errors.AsType[*ddb.CorruptItemError](err)
		if !ok || corrupt.Key != "run-corrupt" || corrupt.Table != runs {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("有効期限に1秒未満の端数があるとき、expires_atを秒に切り上げて保存する", func(t *testing.T) {
		// arrange
		expiresAt := now.Add(time.Hour).Truncate(time.Second).Add(500 * time.Millisecond)
		r, err := run.Restore("run-ttl", "送付先を変えたい", nil, 0, expiresAt)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, r); err != nil {
			t.Fatal(err)
		}

		// act
		out, err := client.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(runs),
			Key:       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: "run-ttl"}},
		})

		// assert
		if err != nil {
			t.Fatal(err)
		}
		got, ok := out.Item["expires_at"].(*types.AttributeValueMemberN)
		if want := strconv.FormatInt(expiresAt.Unix()+1, 10); !ok || got.Value != want {
			t.Fatalf("expires_at = %#v, want %s", out.Item["expires_at"], want)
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
}

func TestIdempotencyStore(t *testing.T) {
	// arrange
	client, _, idem := newClient(t)
	store := ddb.NewIdempotencyStore(client, idem)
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
		client, runs, idem := newClient(t)

		// act
		err := ddb.CreateTables(context.Background(), client, runs, idem)

		// assert
		if err != nil {
			t.Fatal(err)
		}
		out, err := client.DescribeTimeToLive(context.Background(), &dynamodb.DescribeTimeToLiveInput{TableName: aws.String(runs)})
		if err != nil || out.TimeToLiveDescription.TimeToLiveStatus != types.TimeToLiveStatusEnabled {
			t.Fatalf("TTL = %+v, err = %v", out, err)
		}
	})
}
