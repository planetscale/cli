package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type AuthAttemptsService struct {
	ListFn        func(context.Context, *ps.ListAuthAttemptsRequest) (*ps.AuthAttemptPage, error)
	ListFnInvoked bool
}

func (s *AuthAttemptsService) List(ctx context.Context, req *ps.ListAuthAttemptsRequest) (*ps.AuthAttemptPage, error) {
	s.ListFnInvoked = true
	return s.ListFn(ctx, req)
}
