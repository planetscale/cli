package planetscale

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
)

type PostgresVersion struct {
	Type                   string         `json:"type,omitempty"`
	ID                     string         `json:"id"`
	Engine                 DatabaseEngine `json:"engine"`
	MajorVersion           string         `json:"major_version"`
	MinorVersion           string         `json:"minor_version"`
	Version                string         `json:"version"`
	Default                bool           `json:"default"`
	DefaultForMajorVersion bool           `json:"default_for_major_version"`
	Preview                bool           `json:"preview"`
}

type ListOrganizationPostgresVersionsRequest struct {
	Organization string
	Engine       DatabaseEngine
}

type ListBranchPostgresVersionsRequest struct {
	Organization string
	Database     string
	Branch       string
}

type PostgresVersionsService interface {
	ListForOrganization(context.Context, *ListOrganizationPostgresVersionsRequest) ([]PostgresVersion, error)
	ListForBranch(context.Context, *ListBranchPostgresVersionsRequest) ([]PostgresVersion, error)
}

type postgresVersionsService struct{ client *Client }

func (s *postgresVersionsService) ListForOrganization(ctx context.Context, r *ListOrganizationPostgresVersionsRequest) ([]PostgresVersion, error) {
	endpoint := path.Join(organizationsAPIPath, r.Organization, "postgres-versions")
	query := url.Values{}
	if r.Engine != "" {
		query.Set("engine", string(r.Engine))
	}
	return s.list(ctx, endpoint, WithQueryParams(query))
}

func (s *postgresVersionsService) ListForBranch(ctx context.Context, r *ListBranchPostgresVersionsRequest) ([]PostgresVersion, error) {
	endpoint := path.Join(databaseBranchAPIPath(r.Organization, r.Database, r.Branch), "postgres-versions")
	return s.list(ctx, endpoint)
}

func (s *postgresVersionsService) list(ctx context.Context, endpoint string, opts ...RequestOption) ([]PostgresVersion, error) {
	req, err := s.client.newRequest(http.MethodGet, endpoint, nil, opts...)
	if err != nil {
		return nil, fmt.Errorf("error creating request to list PostgreSQL versions: %w", err)
	}
	versions := []PostgresVersion{}
	if err := s.client.do(ctx, req, &versions); err != nil {
		return nil, err
	}
	return versions, nil
}
