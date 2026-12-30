package planetscale

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"time"
)

type DatabaseEngine string

const (
	DatabaseEngineMySQL    DatabaseEngine = "mysql"
	DatabaseEnginePostgres DatabaseEngine = "postgresql"
	DatabaseEngineNeki     DatabaseEngine = "neki"
)

// StorageConfig represents storage configuration for a database or branch.
type StorageConfig struct {
	MinimumStorageBytes   *int64 `json:"minimum_storage_bytes,omitempty"`
	MaximumStorageBytes   *int64 `json:"maximum_storage_bytes,omitempty"`
	StorageIOPS           *int64 `json:"storage_iops,omitempty"`
	StorageThroughputMiBs *int64 `json:"storage_throughput_mibs,omitempty"`
}

// CreateDatabaseRequest encapsulates the request for creating a new database.
type CreateDatabaseRequest struct {
	Organization        string
	Name                string         `json:"name"`
	Notes               string         `json:"notes,omitempty"`
	Region              string         `json:"region,omitempty"`
	ClusterSize         string         `json:"cluster_size,omitempty"`
	Kind                DatabaseEngine `json:"kind,omitempty"`
	Replicas            *int           `json:"replicas,omitempty"`
	MajorVersion        string         `json:"major_version,omitempty"`
	MinorVersion        string         `json:"minor_version,omitempty"`
	Storage             *StorageConfig `json:"storage,omitempty"`
	CloudflareAccountID string         `json:"cloudflare_account_id,omitempty"`
	CloudflareTimestamp string         `json:"cloudflare_timestamp,omitempty"`
	CloudflareSignature string         `json:"cloudflare_signature,omitempty"`
	EncryptionKeyID     string         `json:"encryption_key_id,omitempty"`
}

// DatabaseRequest encapsulates the request for getting a single database.
type GetDatabaseRequest struct {
	Organization string
	Database     string
}

// ListDatabasesRequest encapsulates the request for listing all databases in an
// organization.
type ListDatabasesRequest struct {
	Organization string
}

type ListDatabaseRegionsRequest struct {
	Organization string
	Database     string
}

// DeleteDatabaseRequest encapsulates the request for deleting a database from
// an organization.
type DeleteDatabaseRequest struct {
	Organization string
	Database     string
}

// UpdateDatabaseSettingsRequest encapsulates the request for updating
// database settings.
type UpdateDatabaseSettingsRequest struct {
	Organization                      string  `json:"-"`
	Database                          string  `json:"-"`
	NewName                           *string `json:"new_name,omitempty"`
	AutomaticMigrations               *bool   `json:"automatic_migrations,omitempty"`
	MigrationFramework                *string `json:"migration_framework,omitempty"`
	MigrationTableName                *string `json:"migration_table_name,omitempty"`
	RequireApprovalForDeploy          *bool   `json:"require_approval_for_deploy,omitempty"`
	RestrictBranchRegion              *bool   `json:"restrict_branch_region,omitempty"`
	AllowDataBranching                *bool   `json:"allow_data_branching,omitempty"`
	AllowForeignKeyConstraints        *bool   `json:"allow_foreign_key_constraints,omitempty"`
	InsightsRawQueries                *bool   `json:"insights_raw_queries,omitempty"`
	ProductionBranchWebConsole        *bool   `json:"production_branch_web_console,omitempty"`
	MultipleAdminsRequiredForDeletion *bool   `json:"multiple_admins_required_for_deletion,omitempty"`
	DefaultBranch                     *string `json:"default_branch,omitempty"`
}

// GetDatabaseThrottlerRequest gets the database-level Vitess migration throttler.
type GetDatabaseThrottlerRequest struct {
	Organization string `json:"-"`
	Database     string `json:"-"`
}

// UpdateDatabaseThrottlerRequest updates the database-level Vitess migration throttler.
type UpdateDatabaseThrottlerRequest struct {
	Organization   string                          `json:"-"`
	Database       string                          `json:"-"`
	Ratio          *int                            `json:"ratio,omitempty"`
	Configurations []*UpdateThrottlerConfiguration `json:"configurations,omitempty"`
}

// DatabaseThrottler is the database-level throttler configuration for Vitess
// deploy request migrations. Distinct from per-deploy-request throttler and
// from tablet/vtctld throttler.
type DatabaseThrottler struct {
	Keyspaces      []string                  `json:"keyspaces"`
	Configurable   *ThrottlerConfigurable    `json:"configurable"`
	Configurations []*ThrottlerConfiguration `json:"configurations"`
}

// AggressiveCutoverRequest identifies a database for aggressive cutover ops.
type AggressiveCutoverRequest struct {
	Organization string `json:"-"`
	Database     string `json:"-"`
}

// AggressiveCutover is the database-level Vitess setting that makes future
// deploy requests cut over more aggressively when waiting on table locks.
// Distinct from per-deploy-request force cutover.
type AggressiveCutover struct {
	Enabled bool `json:"enabled"`
}

// DatabaseService is an interface for communicating with the PlanetScale
// Databases API endpoint.
type DatabasesService interface {
	Create(context.Context, *CreateDatabaseRequest) (*Database, error)
	Get(context.Context, *GetDatabaseRequest) (*Database, error)
	List(context.Context, *ListDatabasesRequest, ...ListOption) ([]*Database, error)
	ListRegions(context.Context, *ListDatabaseRegionsRequest, ...ListOption) ([]*Region, error)
	Delete(context.Context, *DeleteDatabaseRequest) (*DatabaseDeletionRequest, error)
	UpdateSettings(context.Context, *UpdateDatabaseSettingsRequest) (*Database, error)
	GetThrottler(context.Context, *GetDatabaseThrottlerRequest) (*DatabaseThrottler, error)
	UpdateThrottler(context.Context, *UpdateDatabaseThrottlerRequest) (*DatabaseThrottler, error)
	GetAggressiveCutover(context.Context, *AggressiveCutoverRequest) (*AggressiveCutover, error)
	EnableAggressiveCutover(context.Context, *AggressiveCutoverRequest) (*AggressiveCutover, error)
	DisableAggressiveCutover(context.Context, *AggressiveCutoverRequest) (*AggressiveCutover, error)
	ListDeleted(context.Context, *ListDatabasesRequest, ...ListOption) (*DeletedDatabasePage, error)
	RestoreDeleted(context.Context, *RestoreDeletedDatabaseRequest) (*Database, error)
	GetDeletionPreview(context.Context, *GetDatabaseRequest) (*DatabaseDeletionPreview, error)
}

// DeletedDatabase is a recently deleted database that may be restorable.
type DeletedDatabase struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Kind              DatabaseEngine `json:"kind"`
	Region            string         `json:"region"`
	DefaultBranch     string         `json:"default_branch"`
	ClusterSize       *string        `json:"cluster_size"`
	DeletedAt         time.Time      `json:"deleted_at"`
	DeletedBy         *string        `json:"deleted_by"`
	BackupCompletedAt *time.Time     `json:"backup_completed_at"`
	RestorableUntil   *time.Time     `json:"restorable_until"`
	Restorable        bool           `json:"restorable"`
	UnavailableReason *string        `json:"unavailable_reason"`
	NameTaken         bool           `json:"name_taken"`
}

// DeletedDatabasePage is one page of deleted databases, newest first.
type DeletedDatabasePage struct {
	Data     []*DeletedDatabase `json:"data"`
	NextPage *int               `json:"next_page"`
}

// RestoreDeletedDatabaseRequest restores a deleted database by ID. Name is an
// optional new name and is only supported for Postgres databases.
type RestoreDeletedDatabaseRequest struct {
	Organization string `json:"-"`
	ID           string `json:"-"`
	Name         string `json:"name,omitempty"`
}

// DatabaseDeletionPreview describes a database's recent traffic and whether
// it could be restored if deleted now.
type DatabaseDeletionPreview struct {
	InUse              bool       `json:"in_use"`
	WindowHours        int        `json:"window_hours"`
	QueryCount         int64      `json:"query_count"`
	EgressBytes        int64      `json:"egress_bytes"`
	LastActivityAt     *time.Time `json:"last_activity_at"`
	RestoreWindowHours int        `json:"restore_window_hours"`
}

// DatabaseDeletionRequest encapsulates the request for deleting a database from
// an organization.
type DatabaseDeletionRequest struct {
	ID    string `json:"id"`
	Actor Actor  `json:"actor"`
}

// DatabaseState represents the state of a database
type DatabaseState string

const (
	DatabasePending         DatabaseState = "pending"
	DatabaseImporting       DatabaseState = "importing"
	DatabaseAwakening       DatabaseState = "awakening"
	DatabaseSleepInProgress DatabaseState = "sleep_in_progress"
	DatabaseSleeping        DatabaseState = "sleeping"
	DatabaseReady           DatabaseState = "ready"
)

// Database represents a PlanetScale database
type Database struct {
	Name                              string         `json:"name"`
	Notes                             string         `json:"notes"`
	Region                            Region         `json:"region"`
	State                             DatabaseState  `json:"state"`
	Kind                              DatabaseEngine `json:"kind"`
	HtmlURL                           string         `json:"html_url"`
	DefaultBranch                     string         `json:"default_branch"`
	RequireApprovalForDeploy          bool           `json:"require_approval_for_deploy"`
	RestrictBranchRegion              bool           `json:"restrict_branch_region"`
	AllowDataBranching                bool           `json:"allow_data_branching"`
	ForeignKeysEnabled                bool           `json:"foreign_keys_enabled"`
	AutomaticMigrations               *bool          `json:"automatic_migrations"`
	InsightsRawQueries                bool           `json:"insights_raw_queries"`
	InsightsEnabled                   bool           `json:"insights_enabled"`
	ProductionBranchWebConsole        bool           `json:"production_branch_web_console"`
	MultipleAdminsRequiredForDeletion bool           `json:"multiple_admins_required_for_deletion"`
	MigrationTableName                *string        `json:"migration_table_name"`
	MigrationFramework                *string        `json:"migration_framework"`
	EncryptionKeyID                   string         `json:"encryption_key_id,omitempty"`
	CreatedAt                         time.Time      `json:"created_at"`
	UpdatedAt                         time.Time      `json:"updated_at"`
}

// Database represents a list of PlanetScale databases
type databasesResponse struct {
	Databases []*Database `json:"data"`
}

type databasesService struct {
	client *Client
}

var _ DatabasesService = &databasesService{}

func NewDatabasesService(client *Client) *databasesService {
	return &databasesService{
		client: client,
	}
}

func (ds *databasesService) List(ctx context.Context, listReq *ListDatabasesRequest, opts ...ListOption) ([]*Database, error) {
	path := databasesAPIPath(listReq.Organization)

	defaultOpts := defaultListOptions(WithPerPage(100))
	for _, opt := range opts {
		err := opt(defaultOpts)
		if err != nil {
			return nil, err
		}
	}

	req, err := ds.client.newRequest(http.MethodGet, path, nil, WithQueryParams(*defaultOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating http request: %w", err)
	}

	dbResponse := databasesResponse{}
	err = ds.client.do(ctx, req, &dbResponse)
	if err != nil {
		return nil, err
	}

	return dbResponse.Databases, nil
}

func (ds *databasesService) ListRegions(ctx context.Context, listReq *ListDatabaseRegionsRequest, opts ...ListOption) ([]*Region, error) {
	pathStr := path.Join(databasesAPIPath(listReq.Organization), listReq.Database, "regions")

	defaultOpts := defaultListOptions(WithPerPage(100))
	for _, opt := range opts {
		if err := opt(defaultOpts); err != nil {
			return nil, err
		}
	}

	req, err := ds.client.newRequest(http.MethodGet, pathStr, nil, WithQueryParams(*defaultOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request for list database regions: %w", err)
	}

	resp := &regionsResponse{}
	if err := ds.client.do(ctx, req, resp); err != nil {
		return nil, err
	}

	return resp.Regions, nil
}

func (ds *databasesService) Create(ctx context.Context, createReq *CreateDatabaseRequest) (*Database, error) {
	req, err := ds.client.newRequest(http.MethodPost, databasesAPIPath(createReq.Organization), createReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for create database: %w", err)
	}

	db := &Database{}
	err = ds.client.do(ctx, req, &db)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func (ds *databasesService) Get(ctx context.Context, getReq *GetDatabaseRequest) (*Database, error) {
	path := path.Join(databasesAPIPath(getReq.Organization), getReq.Database)
	req, err := ds.client.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for get database: %w", err)
	}

	db := &Database{}
	err = ds.client.do(ctx, req, &db)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func (ds *databasesService) Delete(ctx context.Context, deleteReq *DeleteDatabaseRequest) (*DatabaseDeletionRequest, error) {
	path := path.Join(databasesAPIPath(deleteReq.Organization), deleteReq.Database)
	req, err := ds.client.newRequest(http.MethodDelete, path, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for delete database: %w", err)
	}

	var dbr *DatabaseDeletionRequest
	err = ds.client.do(ctx, req, &dbr)
	if err != nil {
		return nil, err
	}

	return dbr, nil
}

func (ds *databasesService) UpdateSettings(ctx context.Context, updateReq *UpdateDatabaseSettingsRequest) (*Database, error) {
	path := path.Join(databasesAPIPath(updateReq.Organization), updateReq.Database)
	req, err := ds.client.newRequest(http.MethodPatch, path, updateReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for update database settings: %w", err)
	}

	db := &Database{}
	err = ds.client.do(ctx, req, &db)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func (ds *databasesService) GetThrottler(ctx context.Context, getReq *GetDatabaseThrottlerRequest) (*DatabaseThrottler, error) {
	pathStr := path.Join(databasesAPIPath(getReq.Organization), getReq.Database, "throttler")
	req, err := ds.client.newRequest(http.MethodGet, pathStr, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for get database throttler: %w", err)
	}

	throttler := &DatabaseThrottler{}
	if err := ds.client.do(ctx, req, throttler); err != nil {
		return nil, err
	}

	return throttler, nil
}

func (ds *databasesService) UpdateThrottler(ctx context.Context, updateReq *UpdateDatabaseThrottlerRequest) (*DatabaseThrottler, error) {
	pathStr := path.Join(databasesAPIPath(updateReq.Organization), updateReq.Database, "throttler")
	req, err := ds.client.newRequest(http.MethodPatch, pathStr, updateReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for update database throttler: %w", err)
	}

	throttler := &DatabaseThrottler{}
	if err := ds.client.do(ctx, req, throttler); err != nil {
		return nil, err
	}

	return throttler, nil
}

func (ds *databasesService) GetAggressiveCutover(ctx context.Context, getReq *AggressiveCutoverRequest) (*AggressiveCutover, error) {
	return ds.doAggressiveCutover(ctx, http.MethodGet, getReq, "get")
}

func (ds *databasesService) EnableAggressiveCutover(ctx context.Context, enableReq *AggressiveCutoverRequest) (*AggressiveCutover, error) {
	return ds.doAggressiveCutover(ctx, http.MethodPost, enableReq, "enable")
}

func (ds *databasesService) DisableAggressiveCutover(ctx context.Context, disableReq *AggressiveCutoverRequest) (*AggressiveCutover, error) {
	return ds.doAggressiveCutover(ctx, http.MethodDelete, disableReq, "disable")
}

func (ds *databasesService) doAggressiveCutover(ctx context.Context, method string, acReq *AggressiveCutoverRequest, action string) (*AggressiveCutover, error) {
	pathStr := path.Join(databasesAPIPath(acReq.Organization), acReq.Database, "aggressive-cutover")
	req, err := ds.client.newRequest(method, pathStr, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for %s database aggressive cutover: %w", action, err)
	}

	status := &AggressiveCutover{}
	if err := ds.client.do(ctx, req, status); err != nil {
		return nil, err
	}

	return status, nil
}

func (ds *databasesService) ListDeleted(ctx context.Context, listReq *ListDatabasesRequest, opts ...ListOption) (*DeletedDatabasePage, error) {
	listOpts := defaultListOptions(opts...)
	req, err := ds.client.newRequest(http.MethodGet, deletedDatabasesAPIPath(listReq.Organization), nil, WithQueryParams(*listOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request for list deleted databases: %w", err)
	}

	page := &DeletedDatabasePage{}
	if err := ds.client.do(ctx, req, page); err != nil {
		return nil, err
	}
	return page, nil
}

func (ds *databasesService) RestoreDeleted(ctx context.Context, restoreReq *RestoreDeletedDatabaseRequest) (*Database, error) {
	pathStr := path.Join(deletedDatabasesAPIPath(restoreReq.Organization), restoreReq.ID, "restore")
	req, err := ds.client.newRequest(http.MethodPost, pathStr, restoreReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for restore deleted database: %w", err)
	}

	db := &Database{}
	if err := ds.client.do(ctx, req, db); err != nil {
		return nil, err
	}
	return db, nil
}

func (ds *databasesService) GetDeletionPreview(ctx context.Context, getReq *GetDatabaseRequest) (*DatabaseDeletionPreview, error) {
	pathStr := path.Join(databasesAPIPath(getReq.Organization), getReq.Database, "deletion-preview")
	req, err := ds.client.newRequest(http.MethodGet, pathStr, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for get database deletion preview: %w", err)
	}

	preview := &DatabaseDeletionPreview{}
	if err := ds.client.do(ctx, req, preview); err != nil {
		return nil, err
	}
	return preview, nil
}

func deletedDatabasesAPIPath(org string) string {
	return path.Join("v1/organizations", org, "deleted-databases")
}

func databasesAPIPath(org string) string {
	return path.Join("v1/organizations", org, "databases")
}
