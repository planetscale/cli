package planetscale

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"time"
)

// NekiExternalShardDataSourceName represents a primary or replica connection for a Neki external shard.
type NekiExternalShardDataSourceName struct {
	Type     string `json:"type,omitempty"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	User     string `json:"user"`
	SSLMode  string `json:"ssl_mode"`
}

// NekiExternalShardConnection holds connection parameters when creating or updating an external shard.
type NekiExternalShardConnection struct {
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Database string `json:"database,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	SSLMode  string `json:"ssl_mode,omitempty"`
}

// NekiExternalShard represents an external shard attached to a Neki branch.
type NekiExternalShard struct {
	Type                    string                           `json:"type,omitempty"`
	ID                      string                           `json:"id"`
	Name                    string                           `json:"name"`
	ClusterName             string                           `json:"cluster_name"`
	ClusterDisplayName      string                           `json:"cluster_display_name"`
	Replicas                int                              `json:"replicas"`
	ReadOnly                bool                             `json:"read_only"`
	Ready                   bool                             `json:"ready"`
	PostgresBranchConnected bool                             `json:"postgres_branch_connected"`
	Primary                 *NekiExternalShardDataSourceName `json:"primary"`
	Replica                 *NekiExternalShardDataSourceName `json:"replica"`
	CreatedAt               time.Time                        `json:"created_at"`
	UpdatedAt               time.Time                        `json:"updated_at"`
}

type nekiExternalShardsResponse struct {
	ExternalShards []*NekiExternalShard `json:"data"`
}

type ListNekiExternalShardsRequest struct {
	Organization string `json:"-"`
	Database     string `json:"-"`
	Branch       string `json:"-"`
	Page         int    `json:"-"`
	PerPage      int    `json:"-"`
}

type GetNekiExternalShardRequest struct {
	Organization  string `json:"-"`
	Database      string `json:"-"`
	Branch        string `json:"-"`
	ExternalShard string `json:"-"`
}

type CreateNekiExternalShardRequest struct {
	Organization     string                       `json:"-"`
	Database         string                       `json:"-"`
	Branch           string                       `json:"-"`
	Name             string                       `json:"name"`
	ReadOnly         *bool                        `json:"read_only,omitempty"`
	Replicas         *int                         `json:"replicas,omitempty"`
	ClusterSize      string                       `json:"cluster_size,omitempty"`
	PostgresBranch   string                       `json:"postgres_branch,omitempty"`
	PostgresDatabase string                       `json:"postgres_database,omitempty"`
	Primary          *NekiExternalShardConnection `json:"primary,omitempty"`
	Replica          *NekiExternalShardConnection `json:"replica,omitempty"`
}

// UpdateNekiExternalShardRequest updates an external shard; only set fields are sent.
// Set RemoveReplica to send "replica": null and remove the replica connection.
type UpdateNekiExternalShardRequest struct {
	Organization  string                       `json:"-"`
	Database      string                       `json:"-"`
	Branch        string                       `json:"-"`
	ExternalShard string                       `json:"-"`
	Replicas      *int                         `json:"replicas,omitempty"`
	ClusterSize   *string                      `json:"cluster_size,omitempty"`
	Primary       *NekiExternalShardConnection `json:"primary,omitempty"`
	Replica       *NekiExternalShardConnection `json:"replica,omitempty"`
	RemoveReplica bool                         `json:"-"`
}

func (r UpdateNekiExternalShardRequest) MarshalJSON() ([]byte, error) {
	type payload struct {
		Replicas    *int                         `json:"replicas,omitempty"`
		ClusterSize *string                      `json:"cluster_size,omitempty"`
		Primary     *NekiExternalShardConnection `json:"primary,omitempty"`
		Replica     *json.RawMessage             `json:"replica,omitempty"`
	}

	p := payload{
		Replicas:    r.Replicas,
		ClusterSize: r.ClusterSize,
		Primary:     r.Primary,
	}
	if r.RemoveReplica {
		null := json.RawMessage("null")
		p.Replica = &null
	} else if r.Replica != nil {
		raw, err := json.Marshal(r.Replica)
		if err != nil {
			return nil, err
		}
		rm := json.RawMessage(raw)
		p.Replica = &rm
	}

	return json.Marshal(p)
}

type DeleteNekiExternalShardRequest struct {
	Organization  string `json:"-"`
	Database      string `json:"-"`
	Branch        string `json:"-"`
	ExternalShard string `json:"-"`
}

// NekiExternalShardsService manages external shards belonging to Neki branches.
type NekiExternalShardsService interface {
	List(context.Context, *ListNekiExternalShardsRequest) ([]*NekiExternalShard, error)
	Get(context.Context, *GetNekiExternalShardRequest) (*NekiExternalShard, error)
	Create(context.Context, *CreateNekiExternalShardRequest) (*NekiExternalShard, error)
	Update(context.Context, *UpdateNekiExternalShardRequest) (*NekiExternalShard, error)
	Delete(context.Context, *DeleteNekiExternalShardRequest) error
}

type nekiExternalShardsService struct{ client *Client }

var _ NekiExternalShardsService = &nekiExternalShardsService{}

func (s *nekiExternalShardsService) List(ctx context.Context, r *ListNekiExternalShardsRequest) ([]*NekiExternalShard, error) {
	values := defaultListOptions(WithPage(r.Page), WithPerPage(r.PerPage))
	request, err := s.client.newRequest(http.MethodGet, nekiExternalShardsAPIPath(r.Organization, r.Database, r.Branch), nil, WithQueryParams(*values.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request to list external shards: %w", err)
	}
	response := &nekiExternalShardsResponse{}
	if err := s.client.do(ctx, request, response); err != nil {
		return nil, err
	}
	return response.ExternalShards, nil
}

func (s *nekiExternalShardsService) Get(ctx context.Context, r *GetNekiExternalShardRequest) (*NekiExternalShard, error) {
	request, err := s.client.newRequest(http.MethodGet, nekiExternalShardAPIPath(r.Organization, r.Database, r.Branch, r.ExternalShard), nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request to get external shard: %w", err)
	}
	shard := &NekiExternalShard{}
	if err := s.client.do(ctx, request, shard); err != nil {
		return nil, err
	}
	return shard, nil
}

func (s *nekiExternalShardsService) Create(ctx context.Context, r *CreateNekiExternalShardRequest) (*NekiExternalShard, error) {
	request, err := s.client.newRequest(http.MethodPost, nekiExternalShardsAPIPath(r.Organization, r.Database, r.Branch), r)
	if err != nil {
		return nil, fmt.Errorf("error creating request to create external shard: %w", err)
	}
	shard := &NekiExternalShard{}
	if err := s.client.do(ctx, request, shard); err != nil {
		return nil, err
	}
	return shard, nil
}

func (s *nekiExternalShardsService) Update(ctx context.Context, r *UpdateNekiExternalShardRequest) (*NekiExternalShard, error) {
	request, err := s.client.newRequest(http.MethodPatch, nekiExternalShardAPIPath(r.Organization, r.Database, r.Branch, r.ExternalShard), r)
	if err != nil {
		return nil, fmt.Errorf("error creating request to update external shard: %w", err)
	}
	shard := &NekiExternalShard{}
	if err := s.client.do(ctx, request, shard); err != nil {
		return nil, err
	}
	return shard, nil
}

func (s *nekiExternalShardsService) Delete(ctx context.Context, r *DeleteNekiExternalShardRequest) error {
	request, err := s.client.newRequest(http.MethodDelete, nekiExternalShardAPIPath(r.Organization, r.Database, r.Branch, r.ExternalShard), nil)
	if err != nil {
		return fmt.Errorf("error creating request to delete external shard: %w", err)
	}
	return s.client.do(ctx, request, nil)
}

func nekiExternalShardsAPIPath(org, database, branch string) string {
	return path.Join(databaseBranchAPIPath(org, database, branch), "external-shards")
}

func nekiExternalShardAPIPath(org, database, branch, shard string) string {
	return path.Join(nekiExternalShardsAPIPath(org, database, branch), shard)
}
