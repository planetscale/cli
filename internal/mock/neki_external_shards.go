package mock

import (
	"context"

	ps "github.com/planetscale/cli/internal/planetscale"
)

type NekiExternalShardsService struct {
	ListFn        func(context.Context, *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error)
	ListFnInvoked bool

	GetFn        func(context.Context, *ps.GetNekiExternalShardRequest) (*ps.NekiExternalShard, error)
	GetFnInvoked bool

	CreateFn        func(context.Context, *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error)
	CreateFnInvoked bool

	UpdateFn        func(context.Context, *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error)
	UpdateFnInvoked bool

	DeleteFn        func(context.Context, *ps.DeleteNekiExternalShardRequest) error
	DeleteFnInvoked bool
}

func (s *NekiExternalShardsService) List(ctx context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
	s.ListFnInvoked = true
	return s.ListFn(ctx, req)
}

func (s *NekiExternalShardsService) Get(ctx context.Context, req *ps.GetNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
	s.GetFnInvoked = true
	return s.GetFn(ctx, req)
}

func (s *NekiExternalShardsService) Create(ctx context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
	s.CreateFnInvoked = true
	return s.CreateFn(ctx, req)
}

func (s *NekiExternalShardsService) Update(ctx context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
	s.UpdateFnInvoked = true
	return s.UpdateFn(ctx, req)
}

func (s *NekiExternalShardsService) Delete(ctx context.Context, req *ps.DeleteNekiExternalShardRequest) error {
	s.DeleteFnInvoked = true
	return s.DeleteFn(ctx, req)
}
