package planetscale

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"time"
)

// KeyspaceShard represents a shard and its cluster sizing configuration within a Vitess keyspace.
type KeyspaceShard struct {
	ID                          string    `json:"id"`
	KeyRange                    string    `json:"key_range"`
	OverrideClusterSize         *string   `json:"override_cluster_size"`
	EffectiveClusterSize        string    `json:"effective_cluster_size"`
	EffectiveClusterDisplayName string    `json:"effective_cluster_display_name"`
	HasOverride                 bool      `json:"has_override"`
	ActiveResize                bool      `json:"active_resize"`
	CreatedAt                   time.Time `json:"created_at"`
	UpdatedAt                   time.Time `json:"updated_at"`
}

// KeyspaceShardResizeRequest represents a resize request for an individual Vitess shard.
type KeyspaceShardResizeRequest struct {
	ID                         string     `json:"id"`
	State                      string     `json:"state"`
	KeyRange                   string     `json:"key_range"`
	ClusterSize                *string    `json:"cluster_name"`
	ClusterDisplayName         *string    `json:"cluster_display_name"`
	PreviousClusterSize        *string    `json:"previous_cluster_name"`
	PreviousClusterDisplayName *string    `json:"previous_cluster_display_name"`
	Reset                      bool       `json:"reset"`
	StartedAt                  *time.Time `json:"started_at"`
	CompletedAt                *time.Time `json:"completed_at"`
	CreatedAt                  time.Time  `json:"created_at"`
	UpdatedAt                  time.Time  `json:"updated_at"`
	QueuedUntil                *time.Time `json:"queued_until"`
	Actor                      *Actor     `json:"actor"`
}

type ListKeyspaceShardsRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
	Page         int
	PerPage      int
}

type EnableKeyspacePerShardSizingRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
}

type ListKeyspaceShardResizesRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
	KeyRange     string
	Page         int
	PerPage      int
}

type CreateKeyspaceShardResizeRequest struct {
	Organization string  `json:"-"`
	Database     string  `json:"-"`
	Branch       string  `json:"-"`
	Keyspace     string  `json:"-"`
	KeyRange     string  `json:"key_range"`
	ClusterSize  *string `json:"cluster_size,omitempty"`
	Reset        bool    `json:"reset,omitempty"`
}

type GetKeyspaceShardResizeRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
	ID           string
}

type CancelKeyspaceShardResizeRequest struct {
	Organization string
	Database     string
	Branch       string
	Keyspace     string
	ID           string
}

type keyspaceShardsResponse struct {
	Shards []*KeyspaceShard `json:"data"`
}

type keyspaceShardResizesResponse struct {
	Resizes []*KeyspaceShardResizeRequest `json:"data"`
}

// ListShards returns the shards and their per-shard sizing for a keyspace.
func (s *keyspacesService) ListShards(ctx context.Context, listReq *ListKeyspaceShardsRequest) ([]*KeyspaceShard, error) {
	values := defaultListOptions(WithPage(listReq.Page), WithPerPage(listReq.PerPage))
	req, err := s.client.newRequest(
		http.MethodGet,
		keyspaceShardsAPIPath(listReq.Organization, listReq.Database, listReq.Branch, listReq.Keyspace),
		nil,
		WithQueryParams(*values.URLValues),
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resp := &keyspaceShardsResponse{}
	if err := s.client.do(ctx, req, resp); err != nil {
		return nil, err
	}

	return resp.Shards, nil
}

// EnablePerShardSizing enables per-shard sizing for a sharded keyspace.
func (s *keyspacesService) EnablePerShardSizing(ctx context.Context, enableReq *EnableKeyspacePerShardSizingRequest) ([]*KeyspaceShard, error) {
	req, err := s.client.newRequest(
		http.MethodPost,
		keyspaceShardsAPIPath(enableReq.Organization, enableReq.Database, enableReq.Branch, enableReq.Keyspace),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resp := &keyspaceShardsResponse{}
	if err := s.client.do(ctx, req, resp); err != nil {
		return nil, err
	}

	return resp.Shards, nil
}

// ListShardResizes returns shard resize requests for a keyspace.
func (s *keyspacesService) ListShardResizes(ctx context.Context, listReq *ListKeyspaceShardResizesRequest) ([]*KeyspaceShardResizeRequest, error) {
	values := defaultListOptions(WithPage(listReq.Page), WithPerPage(listReq.PerPage))
	if listReq.KeyRange != "" {
		values.URLValues.Set("key_range", listReq.KeyRange)
	}

	req, err := s.client.newRequest(
		http.MethodGet,
		keyspaceShardResizesAPIPath(listReq.Organization, listReq.Database, listReq.Branch, listReq.Keyspace),
		nil,
		WithQueryParams(*values.URLValues),
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resp := &keyspaceShardResizesResponse{}
	if err := s.client.do(ctx, req, resp); err != nil {
		return nil, err
	}

	return resp.Resizes, nil
}

// CreateShardResize creates a resize request for a single shard in a keyspace.
func (s *keyspacesService) CreateShardResize(ctx context.Context, createReq *CreateKeyspaceShardResizeRequest) (*KeyspaceShardResizeRequest, error) {
	req, err := s.client.newRequest(
		http.MethodPost,
		keyspaceShardResizesAPIPath(createReq.Organization, createReq.Database, createReq.Branch, createReq.Keyspace),
		createReq,
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resize := &KeyspaceShardResizeRequest{}
	if err := s.client.do(ctx, req, resize); err != nil {
		return nil, err
	}

	return resize, nil
}

// GetShardResize returns a single shard resize request by ID.
func (s *keyspacesService) GetShardResize(ctx context.Context, getReq *GetKeyspaceShardResizeRequest) (*KeyspaceShardResizeRequest, error) {
	req, err := s.client.newRequest(
		http.MethodGet,
		path.Join(keyspaceShardResizesAPIPath(getReq.Organization, getReq.Database, getReq.Branch, getReq.Keyspace), getReq.ID),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resize := &KeyspaceShardResizeRequest{}
	if err := s.client.do(ctx, req, resize); err != nil {
		return nil, err
	}

	return resize, nil
}

// CancelShardResize cancels an active shard resize request by ID.
func (s *keyspacesService) CancelShardResize(ctx context.Context, cancelReq *CancelKeyspaceShardResizeRequest) (*KeyspaceShardResizeRequest, error) {
	req, err := s.client.newRequest(
		http.MethodDelete,
		path.Join(keyspaceShardResizesAPIPath(cancelReq.Organization, cancelReq.Database, cancelReq.Branch, cancelReq.Keyspace), cancelReq.ID),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	resize := &KeyspaceShardResizeRequest{}
	if err := s.client.do(ctx, req, resize); err != nil {
		return nil, err
	}

	return resize, nil
}

func keyspaceShardsAPIPath(org, db, branch, keyspace string) string {
	return path.Join(keyspaceAPIPath(org, db, branch, keyspace), "shards")
}

func keyspaceShardResizesAPIPath(org, db, branch, keyspace string) string {
	return path.Join(keyspaceAPIPath(org, db, branch, keyspace), "shard-resizes")
}
