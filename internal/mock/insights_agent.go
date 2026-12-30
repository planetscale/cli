package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type InsightsAgentService struct {
	ListRunsFn        func(context.Context, *ps.ListInsightsAgentRunsRequest, ...ps.ListOption) ([]*ps.InsightsAgentRun, error)
	ListRunsFnInvoked bool

	GetRunFn        func(context.Context, *ps.GetInsightsAgentRunRequest) (*ps.InsightsAgentRun, error)
	GetRunFnInvoked bool

	CreateRunFn        func(context.Context, *ps.CreateInsightsAgentRunRequest) (*ps.InsightsAgentRun, error)
	CreateRunFnInvoked bool

	CancelRunFn        func(context.Context, *ps.CancelInsightsAgentRunRequest) (*ps.InsightsAgentRun, error)
	CancelRunFnInvoked bool

	RateRunFn        func(context.Context, *ps.RateInsightsAgentRunRequest) (*ps.InsightsAgentRunFeedback, error)
	RateRunFnInvoked bool

	ListSchedulesFn        func(context.Context, *ps.ListInsightsAgentSchedulesRequest) ([]*ps.InsightsAgentSchedule, error)
	ListSchedulesFnInvoked bool

	UpdateScheduleFn        func(context.Context, *ps.UpdateInsightsAgentScheduleRequest) (*ps.InsightsAgentSchedule, error)
	UpdateScheduleFnInvoked bool

	ListSuggestionsFn        func(context.Context, *ps.ListInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error)
	ListSuggestionsFnInvoked bool

	AcceptSuggestionsFn        func(context.Context, *ps.AcceptInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error)
	AcceptSuggestionsFnInvoked bool

	DismissSuggestionFn        func(context.Context, *ps.DismissInsightsAgentSuggestionRequest) (*ps.InsightsAgentSuggestion, error)
	DismissSuggestionFnInvoked bool
}

func (s *InsightsAgentService) ListRuns(ctx context.Context, req *ps.ListInsightsAgentRunsRequest, opts ...ps.ListOption) ([]*ps.InsightsAgentRun, error) {
	s.ListRunsFnInvoked = true
	return s.ListRunsFn(ctx, req, opts...)
}

func (s *InsightsAgentService) GetRun(ctx context.Context, req *ps.GetInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
	s.GetRunFnInvoked = true
	return s.GetRunFn(ctx, req)
}

func (s *InsightsAgentService) CreateRun(ctx context.Context, req *ps.CreateInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
	s.CreateRunFnInvoked = true
	return s.CreateRunFn(ctx, req)
}

func (s *InsightsAgentService) CancelRun(ctx context.Context, req *ps.CancelInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
	s.CancelRunFnInvoked = true
	return s.CancelRunFn(ctx, req)
}

func (s *InsightsAgentService) RateRun(ctx context.Context, req *ps.RateInsightsAgentRunRequest) (*ps.InsightsAgentRunFeedback, error) {
	s.RateRunFnInvoked = true
	return s.RateRunFn(ctx, req)
}

func (s *InsightsAgentService) ListSchedules(ctx context.Context, req *ps.ListInsightsAgentSchedulesRequest) ([]*ps.InsightsAgentSchedule, error) {
	s.ListSchedulesFnInvoked = true
	return s.ListSchedulesFn(ctx, req)
}

func (s *InsightsAgentService) UpdateSchedule(ctx context.Context, req *ps.UpdateInsightsAgentScheduleRequest) (*ps.InsightsAgentSchedule, error) {
	s.UpdateScheduleFnInvoked = true
	return s.UpdateScheduleFn(ctx, req)
}

func (s *InsightsAgentService) ListSuggestions(ctx context.Context, req *ps.ListInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error) {
	s.ListSuggestionsFnInvoked = true
	return s.ListSuggestionsFn(ctx, req)
}

func (s *InsightsAgentService) AcceptSuggestions(ctx context.Context, req *ps.AcceptInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error) {
	s.AcceptSuggestionsFnInvoked = true
	return s.AcceptSuggestionsFn(ctx, req)
}

func (s *InsightsAgentService) DismissSuggestion(ctx context.Context, req *ps.DismissInsightsAgentSuggestionRequest) (*ps.InsightsAgentSuggestion, error) {
	s.DismissSuggestionFnInvoked = true
	return s.DismissSuggestionFn(ctx, req)
}
