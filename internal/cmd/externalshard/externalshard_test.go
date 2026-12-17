package externalshard

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func testHelper(client *ps.Client, out *bytes.Buffer) *cmdutil.Helper {
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(out)
	return &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "acme"},
		Client:  func() (*ps.Client, error) { return client, nil },
	}
}

func testExternalShard() *ps.NekiExternalShard {
	return &ps.NekiExternalShard{
		ID:                 "ext-1",
		Name:               "monolith",
		ClusterName:        "PS_10E_AWS_X86_NEKI",
		ClusterDisplayName: "PS-10E",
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

func listing(shards ...*ps.NekiExternalShard) func(context.Context, *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
	return func(context.Context, *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
		return shards, nil
	}
}

func TestFormatConnection(t *testing.T) {
	c := qt.New(t)
	c.Assert(formatConnection(nil), qt.Equals, "-")
	c.Assert(formatConnection(&ps.NekiExternalShardDataSourceName{Host: "db.example.com", Port: 5432}), qt.Equals, "db.example.com:5432")
	c.Assert(formatConnection(testExternalShard().Primary), qt.Equals, "neki@primary.example.com:5432/monolith")
}

func TestListCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(_ context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			c.Assert(req, qt.DeepEquals, &ps.ListNekiExternalShardsRequest{
				Organization: "acme", Database: "app", Branch: "main", Page: 2, PerPage: 10,
			})
			return []*ps.NekiExternalShard{testExternalShard()}, nil
		},
	}

	cmd := ListCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "--page", "2", "--per-page", "10"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, []*ps.NekiExternalShard{testExternalShard()})
}

func TestListCmdDefaultsToFullPage(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(_ context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			c.Assert(req.Page, qt.Equals, 1)
			c.Assert(req.PerPage, qt.Equals, 100)
			return nil, nil
		},
	}

	cmd := ListCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main"})
	c.Assert(cmd.Execute(), qt.IsNil)
}

func TestListCmdBranchNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: func(context.Context, *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	cmd := ListCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s).*app.*main.*not a Neki branch`)
}

func TestShowCmdResolvesNameAndID(t *testing.T) {
	for _, arg := range []string{"ext-1", "monolith"} {
		t.Run(arg, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			other := &ps.NekiExternalShard{ID: "ext-2", Name: "other"}
			svc := &mock.NekiExternalShardsService{ListFn: listing(other, testExternalShard())}

			cmd := ShowCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
			cmd.SetArgs([]string{"app", "main", arg})
			c.Assert(cmd.Execute(), qt.IsNil)
			c.Assert(svc.GetFnInvoked, qt.IsFalse)
			c.Assert(out.String(), qt.JSONEquals, testExternalShard())
		})
	}
}

func TestShowCmdPrefersIDOverName(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	// A shard named like another shard's ID resolves to the shard with that ID.
	named := &ps.NekiExternalShard{ID: "ext-9", Name: "ext-1"}
	svc := &mock.NekiExternalShardsService{ListFn: listing(named, testExternalShard())}

	cmd := ShowCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestShowCmdPaginatesResolution(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	firstPage := make([]*ps.NekiExternalShard, resolvePageSize)
	for i := range firstPage {
		firstPage[i] = &ps.NekiExternalShard{ID: "filler", Name: "filler"}
	}
	svc := &mock.NekiExternalShardsService{
		ListFn: func(_ context.Context, req *ps.ListNekiExternalShardsRequest) ([]*ps.NekiExternalShard, error) {
			c.Assert(req.PerPage, qt.Equals, resolvePageSize)
			if req.Page == 1 {
				return firstPage, nil
			}
			c.Assert(req.Page, qt.Equals, 2)
			return []*ps.NekiExternalShard{testExternalShard()}, nil
		},
	}

	cmd := ShowCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestShowCmdNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{ListFn: listing(testExternalShard())}

	cmd := ShowCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "missing"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s)external shard.*missing.*does not exist.*`)
}

func TestCreateCmdWithConnections(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		CreateFn: func(_ context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			readOnly, replicas := true, 1
			c.Assert(req, qt.DeepEquals, &ps.CreateNekiExternalShardRequest{
				Organization: "acme",
				Database:     "app",
				Branch:       "main",
				Name:         "monolith",
				ReadOnly:     &readOnly,
				Replicas:     &replicas,
				ClusterSize:  "PS_10E",
				Primary: &ps.NekiExternalShardConnection{
					Host: "primary.example.com", Port: 6432, Database: "monolith", User: "neki", Password: "secret",
				},
				Replica: &ps.NekiExternalShardConnection{
					Host: "replica.example.com", Database: "monolith", User: "neki", Password: "replica-secret",
				},
			})
			return testExternalShard(), nil
		},
	}

	cmd := CreateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetIn(strings.NewReader("secret\n"))
	cmd.SetArgs([]string{"app", "main", "monolith",
		"--read-only", "--replicas", "1", "--cluster-size", "PS-10E",
		"--primary-host", "primary.example.com", "--primary-port", "6432", "--primary-database", "monolith",
		"--primary-user", "neki", "--primary-password", "@-",
		"--replica-host", "replica.example.com", "--replica-database", "monolith",
		"--replica-user", "neki", "--replica-password", "replica-secret",
	})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestCreateCmdOmitsUnsetOptionalFields(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		CreateFn: func(_ context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			body, err := json.Marshal(req)
			c.Assert(err, qt.IsNil)
			c.Assert(string(body), qt.JSONEquals, map[string]any{
				"name":    "monolith",
				"primary": map[string]any{"host": "h", "database": "d", "user": "u", "password": "p"},
			})
			return testExternalShard(), nil
		},
	}

	cmd := CreateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith",
		"--primary-host", "h", "--primary-database", "d", "--primary-user", "u", "--primary-password", "p"})
	c.Assert(cmd.Execute(), qt.IsNil)
}

func TestCreateCmdWithPostgresBranch(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	branches := &mock.DatabaseBranchesService{
		GetFn: func(_ context.Context, req *ps.GetDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetDatabaseBranchRequest{Organization: "acme", Database: "pgdb", Branch: "main"})
			return &ps.DatabaseBranch{ID: "pg-branch-id", Name: "main"}, nil
		},
	}
	svc := &mock.NekiExternalShardsService{
		CreateFn: func(_ context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			c.Assert(req.PostgresBranch, qt.Equals, "pg-branch-id")
			c.Assert(req.PostgresDatabase, qt.Equals, "app")
			c.Assert(req.Primary, qt.IsNil)
			c.Assert(req.Replica, qt.IsNil)
			return testExternalShard(), nil
		},
	}

	cmd := CreateCmd(testHelper(&ps.Client{NekiExternalShards: svc, DatabaseBranches: branches}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--postgres-branch", "pgdb/main", "--postgres-dbname", "app"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
}

func TestCreateCmdWithPostgresBranchID(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		CreateFn: func(_ context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			c.Assert(req.PostgresBranch, qt.Equals, "pg-branch-id")
			return testExternalShard(), nil
		},
	}

	cmd := CreateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--postgres-branch", "pg-branch-id"})
	c.Assert(cmd.Execute(), qt.IsNil)
}

func TestCreateCmdValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string
	}{
		{"no connection", nil, `either --postgres-branch or the --primary-\* connection flags are required`},
		{"branch and primary", []string{"--postgres-branch", "pgdb/main", "--primary-host", "h"}, `--postgres-branch cannot be combined.*`},
		{"branch and replica", []string{"--postgres-branch", "pgdb/main", "--replica-host", "h"}, `--postgres-branch cannot be combined.*`},
		{"dbname without branch", []string{"--primary-host", "h", "--postgres-dbname", "app"}, `--postgres-dbname requires --postgres-branch`},
		{"two stdin passwords", []string{"--primary-password", "@-", "--replica-password", "@-"}, `only one of .* can read from stdin.*`},
		{"bad branch", []string{"--postgres-branch", "pgdb/"}, `invalid --postgres-branch.*`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			svc := &mock.NekiExternalShardsService{}
			cmd := CreateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
			cmd.SetArgs(append([]string{"app", "main", "monolith"}, tt.args...))
			c.Assert(cmd.Execute(), qt.ErrorMatches, tt.err)
			c.Assert(svc.CreateFnInvoked, qt.IsFalse)
		})
	}
}

func TestUpdateCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: listing(testExternalShard()),
		UpdateFn: func(_ context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			replicas, size := 2, "PS_20E"
			c.Assert(req, qt.DeepEquals, &ps.UpdateNekiExternalShardRequest{
				Organization:  "acme",
				Database:      "app",
				Branch:        "main",
				ExternalShard: "ext-1",
				Replicas:      &replicas,
				ClusterSize:   &size,
				Primary:       &ps.NekiExternalShardConnection{Host: "new.example.com", Password: "secret"},
			})
			return testExternalShard(), nil
		},
	}

	cmd := UpdateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--replicas", "2", "--cluster-size", "PS-20E",
		"--primary-host", "new.example.com", "--primary-password", "secret"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestUpdateCmdReplicasZero(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: listing(testExternalShard()),
		UpdateFn: func(_ context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			body, err := json.Marshal(req)
			c.Assert(err, qt.IsNil)
			c.Assert(string(body), qt.JSONEquals, map[string]any{"replicas": 0})
			return testExternalShard(), nil
		},
	}

	cmd := UpdateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1", "--replicas", "0"})
	c.Assert(cmd.Execute(), qt.IsNil)
}

func TestUpdateCmdRemoveReplica(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: listing(testExternalShard()),
		UpdateFn: func(_ context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			body, err := json.Marshal(req)
			c.Assert(err, qt.IsNil)
			c.Assert(string(body), qt.JSONEquals, map[string]any{"replica": nil})
			return testExternalShard(), nil
		},
	}

	cmd := UpdateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--remove-replica"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.UpdateFnInvoked, qt.IsTrue)
}

func TestUpdateCmdValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string
	}{
		{"no flags", nil, `at least one update flag is required`},
		{"remove and set replica", []string{"--remove-replica", "--replica-host", "h"}, `--remove-replica cannot be combined.*`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			svc := &mock.NekiExternalShardsService{}
			cmd := UpdateCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
			cmd.SetArgs(append([]string{"app", "main", "monolith"}, tt.args...))
			c.Assert(cmd.Execute(), qt.ErrorMatches, tt.err)
			c.Assert(svc.UpdateFnInvoked, qt.IsFalse)
		})
	}
}

func TestDeleteCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		ListFn: listing(testExternalShard()),
		DeleteFn: func(_ context.Context, req *ps.DeleteNekiExternalShardRequest) error {
			c.Assert(req, qt.DeepEquals, &ps.DeleteNekiExternalShardRequest{
				Organization: "acme", Database: "app", Branch: "main", ExternalShard: "ext-1",
			})
			return nil
		},
	}

	cmd := DeleteCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, map[string]string{
		"result":            "external shard deleted",
		"external_shard_id": "ext-1",
		"name":              "monolith",
		"branch":            "main",
	})
}

func TestDeleteCmdRequiresForceInJSON(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{}

	cmd := DeleteCmd(testHelper(&ps.Client{NekiExternalShards: svc}, &out))
	cmd.SetArgs([]string{"app", "main", "monolith"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s).*--force.*`)
	c.Assert(svc.ListFnInvoked, qt.IsFalse)
	c.Assert(svc.DeleteFnInvoked, qt.IsFalse)
}
