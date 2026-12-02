package planetscale

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"time"
)

const organizationsAPIPath = "v1/organizations"

// GetOrganizationRequest encapsulates the request for getting a single
// organization.
type GetOrganizationRequest struct {
	Organization string
}

type UpdateOrganizationRequest struct {
	Organization                              string  `json:"-"`
	BillingEmail                              *string `json:"billing_email,omitempty"`
	IDPManagedRoles                           *bool   `json:"idp_managed_roles,omitempty"`
	IDPSSOManagedRoles                        *bool   `json:"idp_sso_managed_roles,omitempty"`
	InvoiceBudgetAlerts                       *bool   `json:"invoice_budget_alerts,omitempty"`
	InvoiceBudgetAmount                       *int64  `json:"invoice_budget_amount,omitempty"`
	MultipleAdminsRequiredForDatabaseDeletion *bool   `json:"multiple_admins_required_for_database_deletion,omitempty"`
}

func (r *UpdateOrganizationRequest) MarshalJSON() ([]byte, error) {
	body := map[string]any{}
	if r.BillingEmail != nil {
		body["billing_email"] = *r.BillingEmail
	}
	if r.IDPManagedRoles != nil {
		body["idp_managed_roles"] = *r.IDPManagedRoles
	}
	if r.IDPSSOManagedRoles != nil {
		body["idp_sso_managed_roles"] = *r.IDPSSOManagedRoles
	}
	if r.InvoiceBudgetAlerts != nil {
		body["invoice_budget_alerts"] = *r.InvoiceBudgetAlerts
	}
	if r.InvoiceBudgetAmount != nil {
		body["invoice_budget_amount"] = *r.InvoiceBudgetAmount
	}
	if r.MultipleAdminsRequiredForDatabaseDeletion != nil {
		body["multiple_admins_required_for_database_deletion"] = *r.MultipleAdminsRequiredForDatabaseDeletion
	}
	return json.Marshal(body)
}

// OrganizationsService is an interface for communicating with the PlanetScale
// Organizations API endpoints.
type OrganizationsService interface {
	Get(context.Context, *GetOrganizationRequest) (*Organization, error)
	Update(context.Context, *UpdateOrganizationRequest) (*Organization, error)
	List(context.Context) ([]*Organization, error)
	ListRegions(context.Context, *ListOrganizationRegionsRequest) ([]*Region, error)
	ListClusterSKUs(context.Context, *ListOrganizationClusterSKUsRequest, ...ListOption) ([]*ClusterSKU, error)
	ListMembers(context.Context, *ListOrganizationMembersRequest, ...ListOption) ([]*OrganizationMembership, error)
	GetMember(context.Context, *GetOrganizationMemberRequest) (*OrganizationMembership, error)
	UpdateMember(context.Context, *UpdateOrganizationMemberRequest) (*OrganizationMembership, error)
	RemoveMember(context.Context, *RemoveOrganizationMemberRequest) error
	ListTeams(context.Context, *ListOrganizationTeamsRequest, ...ListOption) ([]*OrganizationTeam, error)
	GetTeam(context.Context, *GetOrganizationTeamRequest) (*OrganizationTeam, error)
	CreateTeam(context.Context, *CreateOrganizationTeamRequest) (*OrganizationTeam, error)
	UpdateTeam(context.Context, *UpdateOrganizationTeamRequest) (*OrganizationTeam, error)
	DeleteTeam(context.Context, *DeleteOrganizationTeamRequest) error
	ListTeamMembers(context.Context, *ListOrganizationTeamMembersRequest, ...ListOption) ([]*OrganizationTeamMembership, error)
	AddTeamMember(context.Context, *AddOrganizationTeamMemberRequest) (*OrganizationTeamMembership, error)
	RemoveTeamMember(context.Context, *RemoveOrganizationTeamMemberRequest) error
	ListCustomRoles(context.Context, *ListOrganizationCustomRolesRequest, ...ListOption) ([]*OrganizationCustomRole, error)
	CreateCustomRole(context.Context, *CreateOrganizationCustomRoleRequest) (*OrganizationCustomRole, error)
	UpdateCustomRole(context.Context, *UpdateOrganizationCustomRoleRequest) (*OrganizationCustomRole, error)
	DeleteCustomRole(context.Context, *DeleteOrganizationCustomRoleRequest) error
}

// ListRegionsRequest encapsulates the request for getting a list of regions for
// an organization.
type ListOrganizationRegionsRequest struct {
	Organization string
}

// ListOrganizationClusterSKUsRequest encapsulates the request for getting a list of Cluster SKUs for an organization.
type ListOrganizationClusterSKUsRequest struct {
	Organization string
}

// ClusterSKU represents a SKU for a PlanetScale cluster
type ClusterSKU struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	CPU         string `json:"cpu"`
	Memory      int64  `json:"ram"`

	SortOrder int64 `json:"sort_order"`

	Storage *int64 `json:"storage"`

	Rate                 *int64  `json:"rate"`
	ReplicaRate          *int64  `json:"replica_rate"`
	ProviderInstanceType *string `json:"provider_instance_type"`
	Provider             *string `json:"provider"`
	Enabled              bool    `json:"enabled"`
	DefaultVTGate        string  `json:"default_vtgate"`
	DefaultVTGateRate    *int64  `json:"default_vtgate_rate"`

	Metal bool `json:"metal"`
}

// InvoiceBudgetAmount is the organization's expected monthly budget.
// Responses encode this as a JSON string; PATCH accepts an integer.
type InvoiceBudgetAmount string

func (a *InvoiceBudgetAmount) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*a = ""
		return nil
	}

	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*a = InvoiceBudgetAmount(s)
		return nil
	}

	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*a = InvoiceBudgetAmount(n.String())
	return nil
}

// Organization represents a PlanetScale organization.
type Organization struct {
	Name                                      string              `json:"name"`
	BillingEmail                              string              `json:"billing_email"`
	IDPManagedRoles                           bool                `json:"idp_managed_roles"`
	IDPSSOManagedRoles                        bool                `json:"idp_sso_managed_roles"`
	InvoiceBudgetAlerts                       bool                `json:"invoice_budget_alerts"`
	InvoiceBudgetAmount                       InvoiceBudgetAmount `json:"invoice_budget_amount"`
	SuggestedInvoiceBudgetAmount              InvoiceBudgetAmount `json:"suggested_invoice_budget_amount"`
	CreatedAt                                 time.Time           `json:"created_at"`
	UpdatedAt                                 time.Time           `json:"updated_at"`
	RemainingFreeDatabases                    int                 `json:"free_databases_remaining"`
	AllowInsightsAgent                        bool                `json:"allow_insights_agent"`
	MultipleAdminsRequiredForDatabaseDeletion bool                `json:"multiple_admins_required_for_database_deletion"`
}

type organizationsResponse struct {
	Organizations []*Organization `json:"data"`
}

type organizationsService struct {
	client *Client
}

var _ OrganizationsService = &organizationsService{}

func NewOrganizationsService(client *Client) *organizationsService {
	return &organizationsService{
		client: client,
	}
}

// Get fetches a single organization by name.
func (o *organizationsService) Get(ctx context.Context, getReq *GetOrganizationRequest) (*Organization, error) {
	req, err := o.client.newRequest(http.MethodGet, path.Join(organizationsAPIPath, getReq.Organization), nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for get organization: %w", err)
	}

	org := &Organization{}
	if err := o.client.do(ctx, req, &org); err != nil {
		return nil, err
	}

	return org, nil
}

func (o *organizationsService) Update(ctx context.Context, updateReq *UpdateOrganizationRequest) (*Organization, error) {
	req, err := o.client.newRequest(http.MethodPatch, path.Join(organizationsAPIPath, updateReq.Organization), updateReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for update organization: %w", err)
	}

	org := &Organization{}
	if err := o.client.do(ctx, req, &org); err != nil {
		return nil, err
	}

	return org, nil
}

// List returns all the organizations for a user.
func (o *organizationsService) List(ctx context.Context) ([]*Organization, error) {
	req, err := o.client.newRequest(http.MethodGet, organizationsAPIPath, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for list organization: %w", err)
	}

	orgResponse := &organizationsResponse{}
	if err := o.client.do(ctx, req, &orgResponse); err != nil {
		return nil, err
	}

	return orgResponse.Organizations, nil
}

type listRegionsResponse struct {
	Regions []*Region `json:"data"`
}

func (o *organizationsService) ListRegions(ctx context.Context, listReq *ListOrganizationRegionsRequest) ([]*Region, error) {
	req, err := o.client.newRequest(http.MethodGet, path.Join(organizationsAPIPath, listReq.Organization, "regions"), nil)
	if err != nil {
		return nil, err
	}

	listResponse := &listRegionsResponse{}
	if err := o.client.do(ctx, req, &listResponse); err != nil {
		return nil, err
	}

	return listResponse.Regions, nil
}

func (o *organizationsService) ListClusterSKUs(ctx context.Context, listReq *ListOrganizationClusterSKUsRequest, opts ...ListOption) ([]*ClusterSKU, error) {
	path := path.Join(organizationsAPIPath, listReq.Organization, "cluster-size-skus")

	defaultOpts := defaultListOptions()
	for _, opt := range opts {
		err := opt(defaultOpts)
		if err != nil {
			return nil, err
		}
	}

	req, err := o.client.newRequest(http.MethodGet, path, nil, WithQueryParams(*defaultOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	clusterSKUs := []*ClusterSKU{}
	if err := o.client.do(ctx, req, &clusterSKUs); err != nil {
		return nil, err
	}

	return clusterSKUs, nil
}
