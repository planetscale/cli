package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type OrganizationSSOService struct {
	GetFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error)
	GetFnInvoked bool

	EnableFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error)
	EnableFnInvoked bool

	DisableFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error)
	DisableFnInvoked bool

	ConfigureFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.SSOPortal, error)
	ConfigureFnInvoked bool

	EnableDirectoryFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.SSOPortal, error)
	EnableDirectoryFnInvoked bool

	DisableDirectoryFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error)
	DisableDirectoryFnInvoked bool

	ListDomainsFn        func(context.Context, *ps.OrganizationSSORequest) ([]*ps.OrganizationDomain, error)
	ListDomainsFnInvoked bool

	GetDomainFn        func(context.Context, *ps.OrganizationSSODomainRequest) (*ps.OrganizationDomain, error)
	GetDomainFnInvoked bool

	VerifyDomainFn        func(context.Context, *ps.OrganizationSSORequest) (*ps.SSOPortal, error)
	VerifyDomainFnInvoked bool

	DeleteDomainFn        func(context.Context, *ps.OrganizationSSODomainRequest) error
	DeleteDomainFnInvoked bool

	ListChangesFn        func(context.Context, *ps.ListOrganizationSSOChangesRequest, ...ps.ListOption) ([]*ps.SSOChange, error)
	ListChangesFnInvoked bool
}

func (s *OrganizationSSOService) Get(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error) {
	s.GetFnInvoked = true
	return s.GetFn(ctx, req)
}

func (s *OrganizationSSOService) Enable(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error) {
	s.EnableFnInvoked = true
	return s.EnableFn(ctx, req)
}

func (s *OrganizationSSOService) Disable(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error) {
	s.DisableFnInvoked = true
	return s.DisableFn(ctx, req)
}

func (s *OrganizationSSOService) Configure(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.SSOPortal, error) {
	s.ConfigureFnInvoked = true
	return s.ConfigureFn(ctx, req)
}

func (s *OrganizationSSOService) EnableDirectory(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.SSOPortal, error) {
	s.EnableDirectoryFnInvoked = true
	return s.EnableDirectoryFn(ctx, req)
}

func (s *OrganizationSSOService) DisableDirectory(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.OrganizationSSO, error) {
	s.DisableDirectoryFnInvoked = true
	return s.DisableDirectoryFn(ctx, req)
}

func (s *OrganizationSSOService) ListDomains(ctx context.Context, req *ps.OrganizationSSORequest) ([]*ps.OrganizationDomain, error) {
	s.ListDomainsFnInvoked = true
	return s.ListDomainsFn(ctx, req)
}

func (s *OrganizationSSOService) GetDomain(ctx context.Context, req *ps.OrganizationSSODomainRequest) (*ps.OrganizationDomain, error) {
	s.GetDomainFnInvoked = true
	return s.GetDomainFn(ctx, req)
}

func (s *OrganizationSSOService) VerifyDomain(ctx context.Context, req *ps.OrganizationSSORequest) (*ps.SSOPortal, error) {
	s.VerifyDomainFnInvoked = true
	return s.VerifyDomainFn(ctx, req)
}

func (s *OrganizationSSOService) DeleteDomain(ctx context.Context, req *ps.OrganizationSSODomainRequest) error {
	s.DeleteDomainFnInvoked = true
	return s.DeleteDomainFn(ctx, req)
}

func (s *OrganizationSSOService) ListChanges(ctx context.Context, req *ps.ListOrganizationSSOChangesRequest, opts ...ps.ListOption) ([]*ps.SSOChange, error) {
	s.ListChangesFnInvoked = true
	return s.ListChangesFn(ctx, req, opts...)
}
