package planetscale

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"time"
)

// ApprovalRequestsService lists and cancels pending second-admin approval requests.
type ApprovalRequestsService interface {
	ListOrganization(context.Context, *ListOrganizationApprovalRequestsRequest, ...ListOption) ([]*ApprovalRequest, error)
	CancelOrganization(context.Context, *CancelOrganizationApprovalRequestRequest) error
	ListDatabase(context.Context, *ListDatabaseApprovalRequestsRequest, ...ListOption) ([]*ApprovalRequest, error)
	CancelDatabase(context.Context, *CancelDatabaseApprovalRequestRequest) error
	ListKeyspace(context.Context, *ListKeyspaceApprovalRequestsRequest, ...ListOption) ([]*ApprovalRequest, error)
	CancelKeyspace(context.Context, *CancelKeyspaceApprovalRequestRequest) error
}

// ApprovalRequest is an action that needs approval from a second admin.
type ApprovalRequest struct {
	ID         string                `json:"id"`
	Action     string                `json:"action"`
	ExpiresAt  time.Time             `json:"expires_at"`
	ApprovedAt *time.Time            `json:"approved_at"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
	Target     ApprovalRequestTarget `json:"target"`
	Actor      Actor                 `json:"actor"`
	ApprovedBy *Actor                `json:"approved_by"`
}

// ApprovalRequestTarget is the resource the approval request acts on.
type ApprovalRequestTarget struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type ListOrganizationApprovalRequestsRequest struct {
	Organization string
}

type CancelOrganizationApprovalRequestRequest struct {
	Organization string
	ID           string
}

type ListDatabaseApprovalRequestsRequest struct {
	Organization string
	Database     string
}

type CancelDatabaseApprovalRequestRequest struct {
	Organization string
	Database     string
	ID           string
}

type ListKeyspaceApprovalRequestsRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
}

type CancelKeyspaceApprovalRequestRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
	ID           string
}

type approvalRequestsResponse struct {
	Data []*ApprovalRequest `json:"data"`
}

type approvalRequestsService struct {
	client *Client
}

var _ ApprovalRequestsService = &approvalRequestsService{}

func (s *approvalRequestsService) ListOrganization(ctx context.Context, listReq *ListOrganizationApprovalRequestsRequest, opts ...ListOption) ([]*ApprovalRequest, error) {
	return s.list(ctx, organizationApprovalRequestsAPIPath(listReq.Organization), opts...)
}

func (s *approvalRequestsService) CancelOrganization(ctx context.Context, cancelReq *CancelOrganizationApprovalRequestRequest) error {
	return s.cancel(ctx, path.Join(organizationApprovalRequestsAPIPath(cancelReq.Organization), cancelReq.ID))
}

func (s *approvalRequestsService) ListDatabase(ctx context.Context, listReq *ListDatabaseApprovalRequestsRequest, opts ...ListOption) ([]*ApprovalRequest, error) {
	return s.list(ctx, databaseApprovalRequestsAPIPath(listReq.Organization, listReq.Database), opts...)
}

func (s *approvalRequestsService) CancelDatabase(ctx context.Context, cancelReq *CancelDatabaseApprovalRequestRequest) error {
	return s.cancel(ctx, path.Join(databaseApprovalRequestsAPIPath(cancelReq.Organization, cancelReq.Database), cancelReq.ID))
}

func (s *approvalRequestsService) ListKeyspace(ctx context.Context, listReq *ListKeyspaceApprovalRequestsRequest, opts ...ListOption) ([]*ApprovalRequest, error) {
	return s.list(ctx, keyspaceApprovalRequestsAPIPath(listReq.Organization, listReq.Database, listReq.Branch, listReq.Keyspace), opts...)
}

func (s *approvalRequestsService) CancelKeyspace(ctx context.Context, cancelReq *CancelKeyspaceApprovalRequestRequest) error {
	return s.cancel(ctx, path.Join(keyspaceApprovalRequestsAPIPath(cancelReq.Organization, cancelReq.Database, cancelReq.Branch, cancelReq.Keyspace), cancelReq.ID))
}

func (s *approvalRequestsService) list(ctx context.Context, apiPath string, opts ...ListOption) ([]*ApprovalRequest, error) {
	listOpts := defaultListOptions(opts...)
	req, err := s.client.newRequest(http.MethodGet, apiPath, nil, WithQueryParams(*listOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request for list approval requests: %w", err)
	}

	resp := &approvalRequestsResponse{}
	if err := s.client.do(ctx, req, resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func (s *approvalRequestsService) cancel(ctx context.Context, apiPath string) error {
	req, err := s.client.newRequest(http.MethodDelete, apiPath, nil)
	if err != nil {
		return fmt.Errorf("error creating request for cancel approval request: %w", err)
	}
	return s.client.do(ctx, req, nil)
}

func organizationApprovalRequestsAPIPath(org string) string {
	return path.Join("v1/organizations", org, "approval-requests")
}

func databaseApprovalRequestsAPIPath(org, db string) string {
	return path.Join("v1/organizations", org, "databases", db, "approval-requests")
}

func keyspaceApprovalRequestsAPIPath(org, db, branch, keyspace string) string {
	return path.Join(keyspaceAPIPath(org, db, branch, keyspace), "approval-requests")
}
