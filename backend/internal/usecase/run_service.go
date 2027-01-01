// Package usecase は、Run の開始や継続などのユースケースの処理順を定義する。
package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/logctx"
)

// RunService は、Run の開始と継続のユースケースを表す。
type RunService struct {
	runRepository run.Repository
	navigator     run.Navigator
	clock         Clock
	idGenerator   run.IDGenerator
}

// StepResult は、Run の開始か継続で追加したステップと、その判断を表す。
type StepResult struct {
	RunID run.ID
	// Step は、追加したステップの番号（1 から）を表す。
	Step     int
	Decision run.Decision
}

// NewRunService は、RunService を生成する。
func NewRunService(runRepository run.Repository, navigator run.Navigator, clock Clock, idGenerator run.IDGenerator) *RunService {
	return &RunService{runRepository: runRepository, navigator: navigator, clock: clock, idGenerator: idGenerator}
}

// StartRun は、目的 goal で Run を開始し、最初の操作を判断して返す。
func (s *RunService) StartRun(ctx context.Context, goal string, page run.Page) (StepResult, error) {
	r, err := run.Start(s.idGenerator.NewID(), s.clock.Now())
	if err != nil {
		return StepResult{}, fmt.Errorf("start run: %w", err)
	}
	ctx = logctx.WithRunID(ctx, string(r.ID()))
	event, err := run.NewEvent(run.EventSpec{Type: run.GoalEvent, Goal: goal})
	if err != nil {
		return StepResult{}, fmt.Errorf("goal event: %w", err)
	}
	turn, err := r.NewTurn(0, event)
	if err != nil {
		return StepResult{}, fmt.Errorf("new turn: %w", err)
	}
	result, err := s.advance(ctx, r, turn, page)
	if err != nil {
		return StepResult{}, err
	}
	slog.InfoContext(ctx, "run started")
	return result, nil
}

// ContinueRun は、クライアントが最後に表示したステップの番号 base、その後に起きた出来事 event、新しい画面 page を受け取り、次の操作を判断して返す。
func (s *RunService) ContinueRun(ctx context.Context, id run.ID, base int, event run.Event, page run.Page) (StepResult, error) {
	ctx = logctx.WithRunID(ctx, string(id))
	r, err := s.runRepository.Get(ctx, id)
	if err != nil {
		return StepResult{}, fmt.Errorf("get run: %w", err)
	}
	if r.IsExpired(s.clock.Now()) {
		return StepResult{}, fmt.Errorf("run expired: %w", run.ErrNotFound)
	}
	turn, err := r.NewTurn(base, event)
	if err != nil {
		return StepResult{}, fmt.Errorf("new turn: %w", err)
	}
	return s.advance(ctx, r, turn, page)
}

// advance は、turn と page での次の操作を判断して Run にステップを1つ追加し、保存してから、そのステップを返す。
func (s *RunService) advance(ctx context.Context, r *run.Run, turn run.Turn, page run.Page) (StepResult, error) {
	if err := r.CheckStepLimit(turn); err != nil {
		return StepResult{}, fmt.Errorf("check step limit: %w", err)
	}
	decision, err := s.navigator.Decide(ctx, r.NavigationInput(turn, page))
	if err != nil {
		return StepResult{}, fmt.Errorf("decide next action: %w", err)
	}
	slog.InfoContext(ctx, "navigator decided",
		"model", decision.Model, "effort", decision.Effort, "prompt_version", decision.PromptVersion,
		"format", page.Format(), "input_tokens", decision.InputTokens, "output_tokens", decision.OutputTokens,
		"duration_ms", decision.Duration.Milliseconds(), "action_type", string(decision.Action.Type()))
	number, err := r.AddStep(turn, page, decision, s.clock.Now())
	if err != nil {
		return StepResult{}, fmt.Errorf("add step: %w", err)
	}
	if err := s.runRepository.Save(ctx, r); err != nil {
		return StepResult{}, fmt.Errorf("save run: %w", err)
	}
	return StepResult{RunID: r.ID(), Step: number, Decision: r.Steps()[number-1].Decision()}, nil
}
