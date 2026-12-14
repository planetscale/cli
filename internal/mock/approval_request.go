package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type ApprovalRequestsService struct {
	ListOrganizationFn        func(context.Context, *ps.ListOrganizationApprovalRequestsRequest, ...ps.ListOption) ([]*ps.ApprovalRequest, error)
	ListOrganizationFnInvoked bool

	CancelOrganizationFn        func(context.Context, *ps.CancelOrganizationApprovalRequestRequest) error
	CancelOrganizationFnInvoked bool

	ListDatabaseFn        func(context.Context, *ps.ListDatabaseApprovalRequestsRequest, ...ps.ListOption) ([]*ps.ApprovalRequest, error)
	ListDatabaseFnInvoked bool

	CancelDatabaseFn        func(context.Context, *ps.CancelDatabaseApprovalRequestRequest) error
	CancelDatabaseFnInvoked bool

	ListKeyspaceFn        func(context.Context, *ps.ListKeyspaceApprovalRequestsRequest, ...ps.ListOption) ([]*ps.ApprovalRequest, error)
	ListKeyspaceFnInvoked bool

	CancelKeyspaceFn        func(context.Context, *ps.CancelKeyspaceApprovalRequestRequest) error
	CancelKeyspaceFnInvoked bool
}

func (s *ApprovalRequestsService) ListOrganization(ctx context.Context, req *ps.ListOrganizationApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
	s.ListOrganizationFnInvoked = true
	return s.ListOrganizationFn(ctx, req, opts...)
}

func (s *ApprovalRequestsService) CancelOrganization(ctx context.Context, req *ps.CancelOrganizationApprovalRequestRequest) error {
	s.CancelOrganizationFnInvoked = true
	return s.CancelOrganizationFn(ctx, req)
}

func (s *ApprovalRequestsService) ListDatabase(ctx context.Context, req *ps.ListDatabaseApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
	s.ListDatabaseFnInvoked = true
	return s.ListDatabaseFn(ctx, req, opts...)
}

func (s *ApprovalRequestsService) CancelDatabase(ctx context.Context, req *ps.CancelDatabaseApprovalRequestRequest) error {
	s.CancelDatabaseFnInvoked = true
	return s.CancelDatabaseFn(ctx, req)
}

func (s *ApprovalRequestsService) ListKeyspace(ctx context.Context, req *ps.ListKeyspaceApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
	s.ListKeyspaceFnInvoked = true
	return s.ListKeyspaceFn(ctx, req, opts...)
}

func (s *ApprovalRequestsService) CancelKeyspace(ctx context.Context, req *ps.CancelKeyspaceApprovalRequestRequest) error {
	s.CancelKeyspaceFnInvoked = true
	return s.CancelKeyspaceFn(ctx, req)
}
