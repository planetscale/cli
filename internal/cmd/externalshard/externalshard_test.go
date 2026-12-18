package externalshard

import (
	"bytes"
	"context"
	"encoding/json"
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
				ClusterSize:  "PS-20E",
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

	cmd := CreateCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "monolith",
		"--read-only", "--replicas", "1", "--cluster-size", "PS-20E",
		"--primary-host", "primary.example.com", "--primary-port", "6432", "--primary-database", "monolith",
		"--primary-user", "neki", "--primary-password", "secret",
		"--replica-host", "replica.example.com", "--replica-database", "monolith",
		"--replica-user", "neki", "--replica-password", "replica-secret",
	})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestCreateCmdOmitsUnsetFields(t *testing.T) {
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

	cmd := CreateCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "monolith",
		"--primary-host", "h", "--primary-database", "d", "--primary-user", "u", "--primary-password", "p"})
	c.Assert(cmd.Execute(), qt.IsNil)
}

func TestCreateCmdWithPostgresBranch(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		CreateFn: func(_ context.Context, req *ps.CreateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			c.Assert(req.PostgresBranch, qt.Equals, "pg-branch-id")
			c.Assert(req.PostgresDatabase, qt.Equals, "app")
			c.Assert(req.Primary, qt.IsNil)
			c.Assert(req.Replica, qt.IsNil)
			return testExternalShard(), nil
		},
	}

	cmd := CreateCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "monolith", "--postgres-branch", "pg-branch-id", "--postgres-database", "app"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
}

func TestCreateCmdConnectionFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string
	}{
		{"neither", nil, `(?s).*at least one of the flags in the group \[postgres-branch primary-host\] is required`},
		{"branch and primary", []string{"--postgres-branch", "id", "--primary-host", "h"}, `(?s).*\[postgres-branch primary-host\] were all set`},
		{"branch and replica", []string{"--postgres-branch", "id", "--replica-host", "h"}, `(?s).*\[postgres-branch replica-host\] were all set`},
		{"branch and primary user", []string{"--postgres-branch", "id", "--primary-user", "u"}, `(?s).*\[postgres-branch primary-user\] were all set`},
		{"branch and replica password", []string{"--postgres-branch", "id", "--replica-password", "p"}, `(?s).*\[postgres-branch replica-password\] were all set`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			svc := &mock.NekiExternalShardsService{}
			cmd := CreateCmd(testHelper(svc, &out))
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
		UpdateFn: func(_ context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			replicas, size := 2, "PS-20E"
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

	cmd := UpdateCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1", "--replicas", "2", "--cluster-size", "PS-20E",
		"--primary-host", "new.example.com", "--primary-password", "secret"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(out.String(), qt.JSONEquals, testExternalShard())
}

func TestUpdateCmdSendsOnlySetFields(t *testing.T) {
	tests := []struct {
		name string
		args []string
		body map[string]any
	}{
		{"zero replicas", []string{"--replicas", "0"}, map[string]any{"replicas": 0}},
		{"remove replica", []string{"--remove-replica"}, map[string]any{"replica": nil}},
		{"replica password", []string{"--replica-password", "rotated"}, map[string]any{"replica": map[string]any{"password": "rotated"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			svc := &mock.NekiExternalShardsService{
				UpdateFn: func(_ context.Context, req *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
					body, err := json.Marshal(req)
					c.Assert(err, qt.IsNil)
					c.Assert(string(body), qt.JSONEquals, tt.body)
					return testExternalShard(), nil
				},
			}

			cmd := UpdateCmd(testHelper(svc, &out))
			cmd.SetArgs(append([]string{"app", "main", "ext-1"}, tt.args...))
			c.Assert(cmd.Execute(), qt.IsNil)
			c.Assert(svc.UpdateFnInvoked, qt.IsTrue)
		})
	}
}

func TestUpdateCmdValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string
	}{
		{"no flags", nil, `at least one update flag is required`},
		{"remove and set replica", []string{"--remove-replica", "--replica-host", "h"}, `(?s).*\[remove-replica replica-host\] were all set`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var out bytes.Buffer
			svc := &mock.NekiExternalShardsService{}
			cmd := UpdateCmd(testHelper(svc, &out))
			cmd.SetArgs(append([]string{"app", "main", "ext-1"}, tt.args...))
			c.Assert(cmd.Execute(), qt.ErrorMatches, tt.err)
			c.Assert(svc.UpdateFnInvoked, qt.IsFalse)
		})
	}
}

func TestUpdateCmdNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		UpdateFn: func(context.Context, *ps.UpdateNekiExternalShardRequest) (*ps.NekiExternalShard, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	cmd := UpdateCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "missing", "--replicas", "1"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s)external shard.*missing.*does not exist.*`)
}

func TestDeleteCmd(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		DeleteFn: func(_ context.Context, req *ps.DeleteNekiExternalShardRequest) error {
			c.Assert(req, qt.DeepEquals, &ps.DeleteNekiExternalShardRequest{
				Organization:  "acme",
				Database:      "app",
				Branch:        "main",
				ExternalShard: "ext-1",
			})
			return nil
		},
	}

	cmd := DeleteCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.DeleteFnInvoked, qt.IsTrue)
	c.Assert(out.String(), qt.JSONEquals, map[string]string{
		"result":            "external shard deleted",
		"external_shard_id": "ext-1",
		"branch":            "main",
	})
}

func TestDeleteCmdRequiresForceInJSON(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{}

	cmd := DeleteCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "ext-1"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s).*--force.*`)
	c.Assert(svc.DeleteFnInvoked, qt.IsFalse)
}

func TestDeleteCmdNotFound(t *testing.T) {
	c := qt.New(t)
	var out bytes.Buffer
	svc := &mock.NekiExternalShardsService{
		DeleteFn: func(context.Context, *ps.DeleteNekiExternalShardRequest) error {
			return &ps.Error{Code: ps.ErrNotFound}
		},
	}

	cmd := DeleteCmd(testHelper(svc, &out))
	cmd.SetArgs([]string{"app", "main", "missing", "--force"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `(?s)external shard.*missing.*does not exist.*`)
}
