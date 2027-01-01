// Package handler は、HTTP のエンドポイントを提供する。
package handler

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler/oapi"
	"github.com/RIKU-SEINO/annai/backend/internal/logctx"
	"github.com/RIKU-SEINO/annai/backend/internal/usecase"
)

// RunUsecase は、handler が呼び出すユースケースを表す。
type RunUsecase interface {
	// StartRun は、Run を開始し、最初のステップを返す。
	StartRun(ctx context.Context, goal string, page run.Page) (usecase.StepResult, error)
	// ContinueRun は、Run を続け、次のステップを返す。
	ContinueRun(ctx context.Context, id run.ID, base int, event run.Event, page run.Page) (usecase.StepResult, error)
}

// Server は、API のエンドポイントの処理を表す。
type Server struct {
	runUsecase RunUsecase
}

var _ oapi.StrictServerInterface = (*Server)(nil)

// NewServer は、Server を生成する。
func NewServer(runUsecase RunUsecase) *Server {
	return &Server{runUsecase: runUsecase}
}

// RunsStartRun は、POST /runs を処理する。
func (s *Server) RunsStartRun(ctx context.Context, req oapi.RunsStartRunRequestObject) (oapi.RunsStartRunResponseObject, error) {
	page, err := toDomainPage(req.Body.Page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	result, err := s.runUsecase.StartRun(ctx, req.Body.Goal, page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	resp, err := toResponse(result)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	return oapi.RunsStartRun200JSONResponse(resp), nil
}

// RunsContinueRun は、POST /runs/{run_id}/steps を処理する。
func (s *Server) RunsContinueRun(ctx context.Context, req oapi.RunsContinueRunRequestObject) (oapi.RunsContinueRunResponseObject, error) {
	id := run.ID(req.RunId.String())
	ctx = logctx.WithRunID(ctx, string(id))
	event, err := toDomainEvent(req.Body.Event)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	page, err := toDomainPage(req.Body.Page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	result, err := s.runUsecase.ContinueRun(ctx, id, int(req.Body.BaseStep), event, page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	resp, err := toResponse(result)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	return oapi.RunsContinueRun200JSONResponse(resp), nil
}

// toResponse は、ユースケースの結果から API の RunResponse を生成する。
func toResponse(result usecase.StepResult) (oapi.RunResponse, error) {
	runID, err := uuid.Parse(string(result.RunID))
	if err != nil {
		return oapi.RunResponse{}, fmt.Errorf("parse run id: %w", err)
	}
	return oapi.RunResponse{
		RunId:        runID,
		Step:         int32(result.Step), //nolint:gosec // run.MaxSteps がステップの番号を99までに制限している
		Action:       fromAction(result.Decision.Action),
		PreviousDone: result.Decision.PreviousDone,
	}, nil
}

// toDomainPage は、API の Page から run.Page を生成する。
func toDomainPage(p oapi.Page) (run.Page, error) {
	page, err := run.NewPage(p.Url, p.Title, p.Format, p.Content)
	if err != nil {
		return run.Page{}, fmt.Errorf("convert page: %w", err)
	}
	return page, nil
}

// toDomainEvent は、API の Event から run.Event を生成する。
func toDomainEvent(e oapi.Event) (run.Event, error) {
	answer, err := toDomainAnswer(e.Answer)
	if err != nil {
		return run.Event{}, err
	}
	spec := run.EventSpec{Type: run.EventType(e.Type), Succeeded: e.Succeeded, Answer: answer}
	if e.Goal != nil {
		spec.Goal = *e.Goal
	}
	event, err := run.NewEvent(spec)
	if err != nil {
		return run.Event{}, fmt.Errorf("convert event: %w", err)
	}
	return event, nil
}

// toDomainAnswer は、API の Answer から run.Answer を生成する。
func toDomainAnswer(a *oapi.Answer) (run.Answer, error) {
	if a == nil {
		return run.Answer{}, nil
	}
	var (
		answer run.Answer
		err    error
	)
	switch {
	case a.Option != nil && a.Text == nil:
		answer, err = run.NewOptionAnswer(int(*a.Option))
	case a.Text != nil && a.Option == nil:
		answer, err = run.NewTextAnswer(*a.Text)
	default:
		err = fmt.Errorf("answer needs exactly one of option and text: %w", run.ErrInvalidInput)
	}
	if err != nil {
		return run.Answer{}, fmt.Errorf("convert answer: %w", err)
	}
	return answer, nil
}

// fromAction は、run.Action に対応する API の Action を返す。
func fromAction(a run.Action) oapi.Action {
	out := oapi.Action{Type: oapi.ActionType(a.Type()), Message: a.Message()}
	if op, ok := a.Operation(); ok {
		out.Operation = new(fromOperation(op))
		out.Confirm = new(a.Confirm())
	}
	if targets := a.Targets(); len(targets) > 0 {
		out.Targets = new(toInt32s(targets))
	}
	if a.Label() != "" {
		out.Label = new(a.Label())
	}
	if options := a.Options(); len(options) > 0 {
		out.Options = new(fromOptions(options))
	}
	if a.Outcome() != "" {
		out.Outcome = new(oapi.Outcome(a.Outcome()))
	}
	if a.Reason() != "" {
		out.Reason = new(oapi.Reason(a.Reason()))
	}
	return out
}

// fromOperation は、run.Operation に対応する API の Operation を返す。
func fromOperation(op run.Operation) oapi.Operation {
	out := oapi.Operation{Kind: oapi.OperationKind(op.Kind())}
	if t, ok := op.Target(); ok {
		out.Target = new(int32(t)) //nolint:gosec // run.NewOperation が要素のインデックスを32ビットの範囲に制限している
	}
	if op.Value() != "" {
		out.Value = new(op.Value())
	}
	return out
}

// toInt32s は、要素のインデックスの並びを、API の32ビットの整数の並びに変換して返す。
func toInt32s(targets []int) []int32 {
	out := make([]int32, 0, len(targets))
	for _, t := range targets {
		out = append(out, int32(t)) //nolint:gosec // run.NewAction が要素のインデックスを32ビットの範囲に制限している
	}
	return out
}

// fromOptions は、run.Option の並びに対応する API の Option の並びを返す。
func fromOptions(options []run.Option) []oapi.Option {
	out := make([]oapi.Option, 0, len(options))
	for _, o := range options {
		v := oapi.Option{Label: o.Label}
		if o.Description != "" {
			v.Description = new(o.Description)
		}
		out = append(out, v)
	}
	return out
}
