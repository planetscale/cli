package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type EventsService struct {
	ListFn        func(context.Context, *ps.ListEventsRequest, ...ps.ListOption) ([]*ps.DatabaseEvent, error)
	ListFnInvoked bool
}

func (s *EventsService) List(ctx context.Context, req *ps.ListEventsRequest, opts ...ps.ListOption) ([]*ps.DatabaseEvent, error) {
	s.ListFnInvoked = true
	return s.ListFn(ctx, req, opts...)
}
