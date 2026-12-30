package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type KeyspacesService struct {
	ListFn        func(context.Context, *ps.ListKeyspacesRequest) ([]*ps.Keyspace, error)
	ListFnInvoked bool

	GetFn        func(context.Context, *ps.GetKeyspaceRequest) (*ps.Keyspace, error)
	GetFnInvoked bool

	UpdateReadOnlyRegionsFn        func(context.Context, *ps.UpdateReadOnlyRegionsRequest) ([]*ps.ReadOnlyRegionKeyspace, error)
	UpdateReadOnlyRegionsFnInvoked bool

	UpdateReadOnlyRegionStorageFn        func(context.Context, *ps.UpdateReadOnlyRegionStorageRequest) (*ps.ReadOnlyRegionKeyspace, error)
	UpdateReadOnlyRegionStorageFnInvoked bool

	VSchemaFn        func(context.Context, *ps.GetKeyspaceVSchemaRequest) (*ps.VSchema, error)
	VSchemaFnInvoked bool

	UpdateVSchemaFn        func(context.Context, *ps.UpdateKeyspaceVSchemaRequest) (*ps.VSchema, error)
	UpdateVSchemaFnInvoked bool

	CreateFn        func(context.Context, *ps.CreateKeyspaceRequest) (*ps.Keyspace, error)
	CreateFnInvoked bool

	CreateExternalFn        func(context.Context, *ps.CreateExternalKeyspaceRequest) (*ps.Keyspace, error)
	CreateExternalFnInvoked bool

	LintExternalFn        func(context.Context, *ps.LintExternalKeyspaceRequest) (*ps.LintExternalKeyspaceResponse, error)
	LintExternalFnInvoked bool

	DeleteFn        func(context.Context, *ps.DeleteKeyspaceRequest) (*ps.KeyspaceDeletionRequest, error)
	DeleteFnInvoked bool

	ResizeFn        func(context.Context, *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error)
	ResizeFnInvoked bool

	CancelResizeFn        func(context.Context, *ps.CancelKeyspaceResizeRequest) error
	CancelResizeFnInvoked bool

	ResizeStatusFn        func(context.Context, *ps.KeyspaceResizeStatusRequest) (*ps.KeyspaceResizeRequest, error)
	ResizeStatusFnInvoked bool

	RolloutStatusFn        func(context.Context, *ps.KeyspaceRolloutStatusRequest) (*ps.KeyspaceRollout, error)
	RolloutStatusFnInvoked bool

	UpdateSettingsFn        func(context.Context, *ps.UpdateKeyspaceSettingsRequest) (*ps.Keyspace, error)
	UpdateSettingsFnInvoked bool

	ListParametersFn            func(context.Context, *ps.ListKeyspaceParametersRequest) (*ps.KeyspaceParameters, error)
	ListParametersFnInvoked     bool
	CreateConfigChangeFn        func(context.Context, *ps.CreateKeyspaceConfigChangeRequest) (*ps.VitessConfigChange, error)
	CreateConfigChangeFnInvoked bool
	ListConfigChangesFn         func(context.Context, *ps.ListKeyspaceConfigChangesRequest) ([]*ps.VitessConfigChange, error)
	ListConfigChangesFnInvoked  bool
	GetConfigChangeFn           func(context.Context, *ps.GetKeyspaceConfigChangeRequest) (*ps.VitessConfigChange, error)
	GetConfigChangeFnInvoked    bool
	CancelConfigChangeFn        func(context.Context, *ps.CancelKeyspaceConfigChangeRequest) error
	CancelConfigChangeFnInvoked bool

	ListShardsFn                  func(context.Context, *ps.ListKeyspaceShardsRequest) ([]*ps.KeyspaceShard, error)
	ListShardsFnInvoked           bool
	EnablePerShardSizingFn        func(context.Context, *ps.EnableKeyspacePerShardSizingRequest) ([]*ps.KeyspaceShard, error)
	EnablePerShardSizingFnInvoked bool
	ListShardResizesFn            func(context.Context, *ps.ListKeyspaceShardResizesRequest) ([]*ps.KeyspaceShardResizeRequest, error)
	ListShardResizesFnInvoked     bool
	CreateShardResizeFn           func(context.Context, *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error)
	CreateShardResizeFnInvoked    bool
	GetShardResizeFn              func(context.Context, *ps.GetKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error)
	GetShardResizeFnInvoked       bool
	CancelShardResizeFn           func(context.Context, *ps.CancelKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error)
	CancelShardResizeFnInvoked    bool
}

func (s *KeyspacesService) List(ctx context.Context, req *ps.ListKeyspacesRequest) ([]*ps.Keyspace, error) {
	s.ListFnInvoked = true
	return s.ListFn(ctx, req)
}

func (s *KeyspacesService) Get(ctx context.Context, req *ps.GetKeyspaceRequest) (*ps.Keyspace, error) {
	s.GetFnInvoked = true
	return s.GetFn(ctx, req)
}

func (s *KeyspacesService) UpdateReadOnlyRegions(ctx context.Context, req *ps.UpdateReadOnlyRegionsRequest) ([]*ps.ReadOnlyRegionKeyspace, error) {
	s.UpdateReadOnlyRegionsFnInvoked = true
	return s.UpdateReadOnlyRegionsFn(ctx, req)
}

func (s *KeyspacesService) UpdateReadOnlyRegionStorage(ctx context.Context, req *ps.UpdateReadOnlyRegionStorageRequest) (*ps.ReadOnlyRegionKeyspace, error) {
	s.UpdateReadOnlyRegionStorageFnInvoked = true
	return s.UpdateReadOnlyRegionStorageFn(ctx, req)
}

func (s *KeyspacesService) VSchema(ctx context.Context, req *ps.GetKeyspaceVSchemaRequest) (*ps.VSchema, error) {
	s.VSchemaFnInvoked = true
	return s.VSchemaFn(ctx, req)
}

func (s *KeyspacesService) UpdateVSchema(ctx context.Context, req *ps.UpdateKeyspaceVSchemaRequest) (*ps.VSchema, error) {
	s.UpdateVSchemaFnInvoked = true
	return s.UpdateVSchemaFn(ctx, req)
}

func (s *KeyspacesService) Create(ctx context.Context, req *ps.CreateKeyspaceRequest) (*ps.Keyspace, error) {
	s.CreateFnInvoked = true
	return s.CreateFn(ctx, req)
}

func (s *KeyspacesService) CreateExternal(ctx context.Context, req *ps.CreateExternalKeyspaceRequest) (*ps.Keyspace, error) {
	s.CreateExternalFnInvoked = true
	return s.CreateExternalFn(ctx, req)
}

func (s *KeyspacesService) LintExternal(ctx context.Context, req *ps.LintExternalKeyspaceRequest) (*ps.LintExternalKeyspaceResponse, error) {
	s.LintExternalFnInvoked = true
	return s.LintExternalFn(ctx, req)
}

func (s *KeyspacesService) Delete(ctx context.Context, req *ps.DeleteKeyspaceRequest) (*ps.KeyspaceDeletionRequest, error) {
	s.DeleteFnInvoked = true
	return s.DeleteFn(ctx, req)
}

func (s *KeyspacesService) Resize(ctx context.Context, req *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error) {
	s.ResizeFnInvoked = true
	return s.ResizeFn(ctx, req)
}

func (s *KeyspacesService) CancelResize(ctx context.Context, req *ps.CancelKeyspaceResizeRequest) error {
	s.CancelResizeFnInvoked = true
	return s.CancelResizeFn(ctx, req)
}

func (s *KeyspacesService) ResizeStatus(ctx context.Context, req *ps.KeyspaceResizeStatusRequest) (*ps.KeyspaceResizeRequest, error) {
	s.ResizeStatusFnInvoked = true
	return s.ResizeStatusFn(ctx, req)
}

func (s *KeyspacesService) RolloutStatus(ctx context.Context, req *ps.KeyspaceRolloutStatusRequest) (*ps.KeyspaceRollout, error) {
	s.RolloutStatusFnInvoked = true
	return s.RolloutStatusFn(ctx, req)
}

func (s *KeyspacesService) UpdateSettings(ctx context.Context, req *ps.UpdateKeyspaceSettingsRequest) (*ps.Keyspace, error) {
	s.UpdateSettingsFnInvoked = true
	return s.UpdateSettingsFn(ctx, req)
}

func (s *KeyspacesService) ListParameters(ctx context.Context, req *ps.ListKeyspaceParametersRequest) (*ps.KeyspaceParameters, error) {
	s.ListParametersFnInvoked = true
	return s.ListParametersFn(ctx, req)
}

func (s *KeyspacesService) CreateConfigChange(ctx context.Context, req *ps.CreateKeyspaceConfigChangeRequest) (*ps.VitessConfigChange, error) {
	s.CreateConfigChangeFnInvoked = true
	return s.CreateConfigChangeFn(ctx, req)
}

func (s *KeyspacesService) ListConfigChanges(ctx context.Context, req *ps.ListKeyspaceConfigChangesRequest) ([]*ps.VitessConfigChange, error) {
	s.ListConfigChangesFnInvoked = true
	return s.ListConfigChangesFn(ctx, req)
}

func (s *KeyspacesService) GetConfigChange(ctx context.Context, req *ps.GetKeyspaceConfigChangeRequest) (*ps.VitessConfigChange, error) {
	s.GetConfigChangeFnInvoked = true
	return s.GetConfigChangeFn(ctx, req)
}

func (s *KeyspacesService) CancelConfigChange(ctx context.Context, req *ps.CancelKeyspaceConfigChangeRequest) error {
	s.CancelConfigChangeFnInvoked = true
	return s.CancelConfigChangeFn(ctx, req)
}

func (s *KeyspacesService) ListShards(ctx context.Context, req *ps.ListKeyspaceShardsRequest) ([]*ps.KeyspaceShard, error) {
	s.ListShardsFnInvoked = true
	return s.ListShardsFn(ctx, req)
}

func (s *KeyspacesService) EnablePerShardSizing(ctx context.Context, req *ps.EnableKeyspacePerShardSizingRequest) ([]*ps.KeyspaceShard, error) {
	s.EnablePerShardSizingFnInvoked = true
	return s.EnablePerShardSizingFn(ctx, req)
}

func (s *KeyspacesService) ListShardResizes(ctx context.Context, req *ps.ListKeyspaceShardResizesRequest) ([]*ps.KeyspaceShardResizeRequest, error) {
	s.ListShardResizesFnInvoked = true
	return s.ListShardResizesFn(ctx, req)
}

func (s *KeyspacesService) CreateShardResize(ctx context.Context, req *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
	s.CreateShardResizeFnInvoked = true
	return s.CreateShardResizeFn(ctx, req)
}

func (s *KeyspacesService) GetShardResize(ctx context.Context, req *ps.GetKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
	s.GetShardResizeFnInvoked = true
	return s.GetShardResizeFn(ctx, req)
}

func (s *KeyspacesService) CancelShardResize(ctx context.Context, req *ps.CancelKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
	s.CancelShardResizeFnInvoked = true
	return s.CancelShardResizeFn(ctx, req)
}
