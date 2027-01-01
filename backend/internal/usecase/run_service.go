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

// NewRunService は、RunService を生成する。
func NewRunService(runRepository run.Repository, navigator run.Navigator, clock Clock, idGenerator run.IDGenerator) *RunService {
	return &RunService{runRepository: runRepository, navigator: navigator, clock: clock, idGenerator: idGenerator}
}

// StartRun は、Run を開始し、最初の操作を判断して返す。
func (s *RunService) StartRun(ctx context.Context, goal string, page run.Page) (run.ID, run.Action, error) {
	r, err := run.Start(s.idGenerator.NewID(), goal, s.clock.Now())
	if err != nil {
		return "", run.Action{}, fmt.Errorf("start run: %w", err)
	}
	ctx = logctx.WithRunID(ctx, string(r.ID()))
	action, err := s.advance(ctx, r, page)
	if err != nil {
		return "", run.Action{}, err
	}
	slog.InfoContext(ctx, "run started")
	return r.ID(), action, nil
}

// ContinueRun は、前の操作の結果、ask への回答、新しい画面を受け取り、次の操作を判断して返す。
func (s *RunService) ContinueRun(ctx context.Context, id run.ID, result run.StepResult, answer run.Answer, page run.Page) (run.Action, error) {
	ctx = logctx.WithRunID(ctx, string(id))
	r, err := s.runRepository.Get(ctx, id)
	if err != nil {
		return run.Action{}, fmt.Errorf("get run: %w", err)
	}
	if r.IsExpired(s.clock.Now()) {
		return run.Action{}, fmt.Errorf("run expired: %w", run.ErrNotFound)
	}
	if err := r.RecordResult(result, answer); err != nil {
		return run.Action{}, fmt.Errorf("record result: %w", err)
	}
	return s.advance(ctx, r, page)
}

// advance は、page での次の操作を判断して Run にステップを1つ追加し、保存してから、その操作を返す。
func (s *RunService) advance(ctx context.Context, r *run.Run, page run.Page) (run.Action, error) {
	if err := r.CheckStepLimit(); err != nil {
		return run.Action{}, fmt.Errorf("check step limit: %w", err)
	}
	decision, err := s.navigator.Decide(ctx, r.NavigationInput(page))
	if err != nil {
		return run.Action{}, fmt.Errorf("decide next action: %w", err)
	}
	slog.InfoContext(ctx, "navigator decided",
		"model", decision.Model, "effort", decision.Effort, "prompt_version", decision.PromptVersion,
		"format", page.Format(), "input_tokens", decision.InputTokens, "output_tokens", decision.OutputTokens,
		"duration_ms", decision.Duration.Milliseconds(), "action_type", string(decision.Action.Type()))
	if err := r.AddStep(page, decision, s.clock.Now()); err != nil {
		return run.Action{}, fmt.Errorf("add step: %w", err)
	}
	if err := s.runRepository.Save(ctx, r); err != nil {
		return run.Action{}, fmt.Errorf("save run: %w", err)
	}
	return decision.Action, nil
}
