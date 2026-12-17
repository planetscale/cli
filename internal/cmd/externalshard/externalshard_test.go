package externalshard

import (
	"bytes"
	"context"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func testHelper(svc ps.NekiExternalShardsService, out *bytes.Buffer) *cmdutil.Helper {
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(out)
	return &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "acme"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{NekiExternalShards: svc}, nil
		},
	}
}

func testExternalShard() *ps.NekiExternalShard {
	return &ps.NekiExternalShard{
		ID:                 "ext-1",
		Name:               "monolith",
		ClusterName:        "PS_10E_AWS_X86_NEKI",
		ClusterDisplayName: "PS-10",
		Ready:              true,
		Primary: &ps.NekiExternalShardDataSourceName{
			Host:     "primary.example.com",
			Port:     5432,
			Database: "monolith",
			User:     "neki",
			SSLMode:  "require",
		},
		CreatedAt: time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC),
	}
}

func TestFormatConnection(t *testing.T) {
	c := qt.New(t)
	c.Assert(formatConnection(nil), qt.Equals, "-")
	c.Assert(formatConnection(&ps.NekiExternalShardDataSourceName{Host: "db.example.com", Port: 5432}), qt.Equals, "db.example.com:5432")
	c.Assert(formatConnection(testExternalShard().Primary), qt.Equals, "neki@primary.example.com:5432/monolith")
}

func TestShowCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		GetFn: func(_ context.Context, req *ps.GetNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetNekiExternalShardRequest{
				Organization:  "acme",
				Database:      "app",
				Branch:        "main",
				ExternalShard: "ext-1",
			})
			return testExternalShard(), nil
		},
	}

	cmd := ShowCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.GetFnInvoked, qt.IsTrue)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestShowCmdNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		GetFn: func(context.Context, *ps.GetNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	cmd := ShowCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "missing"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s)external shard.*missing.*does not exist in branch.*main.*database.*app.*`)
}

func TestListCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(_ context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			c.Assert(req, qt.DeepEquals, &ps.ListNekiExternalShardsRequest{
				Organization: "acme",
				Database:     "app",
				Branch:       "main",
				Page:         2,
				PerPage:      10,
			})
			return []*ps.NekiExternalShard{testExternalShard()}, nil
		},
	}

	cmd := ListCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "--page", "2", "--per-page", "10"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListFnInvoked, qt.IsTrue)
	c.Assert(out.String(), qt.JSONEquals, []*ps.NekiExternalShard{testExternalShard()})
}

func TestListCmdDefaultPerPage(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(_ context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			c.Assert(req.PerPage, qt.Equals, 100)
			return nil, nil
		},
	}

	cmd := ListCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, []*ps.NekiExternalShard{})
}

func TestListCmdBranchNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(context.Context, *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	cmd := ListCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s)database.*app.*or branch.*main.*does not exist, or the branch is not a Neki branch`)
}
