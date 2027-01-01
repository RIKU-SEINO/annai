// Package handler は、HTTP のエンドポイントを提供する。
package handler

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
	"github.com/RIKU-SEINO/annai/backend/internal/handler/oapi"
	"github.com/RIKU-SEINO/annai/backend/internal/logctx"
)

// RunUsecase は、handler が呼び出すユースケースを表す。
type RunUsecase interface {
	// StartRun は、Run を開始し、run_id と最初の操作を返す。
	StartRun(ctx context.Context, goal string, page run.Page) (run.ID, run.Action, error)
	// ContinueRun は、Run を続け、次の操作を返す。
	ContinueRun(ctx context.Context, id run.ID, result run.StepResult, answer run.Answer, page run.Page) (run.Action, error)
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
	id, action, err := s.runUsecase.StartRun(ctx, req.Body.Goal, page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	runID, err := uuid.Parse(string(id))
	if err != nil {
		return errorResponse(ctx, fmt.Errorf("parse run id: %w", err)), nil
	}
	return oapi.RunsStartRun200JSONResponse{RunId: runID, Action: fromAction(action)}, nil
}

// RunsContinueRun は、POST /runs/{run_id}/steps を処理する。
func (s *Server) RunsContinueRun(ctx context.Context, req oapi.RunsContinueRunRequestObject) (oapi.RunsContinueRunResponseObject, error) {
	id := run.ID(req.RunId.String())
	ctx = logctx.WithRunID(ctx, string(id))
	result, err := run.ParseStepResult(string(req.Body.Result))
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	answer, err := toDomainAnswer(req.Body.Answer)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	page, err := toDomainPage(req.Body.Page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	action, err := s.runUsecase.ContinueRun(ctx, id, result, answer, page)
	if err != nil {
		return errorResponse(ctx, err), nil
	}
	return oapi.RunsContinueRun200JSONResponse{RunId: req.RunId, Action: fromAction(action)}, nil
}

// toDomainPage は、API の Page から run.Page を生成する。
func toDomainPage(p oapi.Page) (run.Page, error) {
	page, err := run.NewPage(p.Url, p.Title, p.Format, p.Content)
	if err != nil {
		return run.Page{}, fmt.Errorf("convert page: %w", err)
	}
	return page, nil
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
	if t, ok := a.Target(); ok {
		v := int32(t) //nolint:gosec // run.NewAction が要素のインデックスを32ビットの範囲に制限している
		out.Target = &v
	}
	if a.Value() != "" {
		v := a.Value()
		out.Value = &v
	}
	if a.Label() != "" {
		v := a.Label()
		out.Label = &v
	}
	if options := a.Options(); len(options) > 0 {
		out.Options = new(fromOptions(options))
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
