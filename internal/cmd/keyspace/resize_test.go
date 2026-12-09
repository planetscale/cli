package keyspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func TestKeyspace_ResizeCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON

	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "main"
	keyspace := "sharded"

	ts := time.Now()

	krr := &ps.KeyspaceResizeRequest{
		ID:        "wantid",
		State:     "completed",
		CreatedAt: ts,
		UpdatedAt: ts,
		Actor:     nil,
	}

	svc := &mock.KeyspacesService{
		ResizeFn: func(ctx context.Context, req *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Branch, qt.Equals, branch)
			c.Assert(req.Keyspace, qt.Equals, keyspace)
			c.Assert(*req.ExtraReplicas, qt.Equals, uint(3))
			c.Assert(*req.ClusterSize, qt.Equals, "PS-10")
			c.Assert(req.ReadOnlyReplicas, qt.IsNil)

			return krr, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Keyspaces: svc,
			}, nil
		},
	}

	cmd := ResizeCmd(ch)
	cmd.SetArgs([]string{db, branch, keyspace, "--additional-replicas", "3", "--cluster-size", "PS-10"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	c.Assert(svc.ResizeFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, krr)
}

func TestKeyspace_ResizeCmdOnlyClusterSize(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON

	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "main"
	keyspace := "sharded"

	ts := time.Now()

	krr := &ps.KeyspaceResizeRequest{
		ID:        "wantid",
		State:     "completed",
		CreatedAt: ts,
		UpdatedAt: ts,
		Actor:     nil,
	}

	svc := &mock.KeyspacesService{
		ResizeFn: func(ctx context.Context, req *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Branch, qt.Equals, branch)
			c.Assert(req.Keyspace, qt.Equals, keyspace)
			c.Assert(req.ExtraReplicas, qt.IsNil)
			c.Assert(*req.ClusterSize, qt.Equals, "PS-10")
			c.Assert(req.ReadOnlyReplicas, qt.IsNil)

			body, err := json.Marshal(req)
			c.Assert(err, qt.IsNil)
			c.Assert(string(body), qt.Not(qt.Contains), "rdonly_replicas")

			return krr, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Keyspaces: svc,
			}, nil
		},
	}

	cmd := ResizeCmd(ch)
	cmd.SetArgs([]string{db, branch, keyspace, "--cluster-size", "PS-10"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	c.Assert(svc.ResizeFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, krr)
}

func TestKeyspace_ResizeCmdOnlyReplicas(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON

	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "main"
	keyspace := "sharded"

	ts := time.Now()

	krr := &ps.KeyspaceResizeRequest{
		ID:        "wantid",
		State:     "completed",
		CreatedAt: ts,
		UpdatedAt: ts,
		Actor:     nil,
	}

	svc := &mock.KeyspacesService{
		ResizeFn: func(ctx context.Context, req *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Branch, qt.Equals, branch)
			c.Assert(req.Keyspace, qt.Equals, keyspace)
			c.Assert(*req.ExtraReplicas, qt.Equals, uint(3))
			c.Assert(req.ClusterSize, qt.IsNil)
			c.Assert(req.ReadOnlyReplicas, qt.IsNil)

			return krr, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Keyspaces: svc,
			}, nil
		},
	}

	cmd := ResizeCmd(ch)
	cmd.SetArgs([]string{db, branch, keyspace, "--additional-replicas", "3"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	c.Assert(svc.ResizeFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, krr)
}

func TestKeyspace_ResizeCmdReadOnlyReplicas(t *testing.T) {
	tests := []struct {
		name     string
		arg      string
		want     uint
		previous uint
	}{
		{name: "set", arg: "2", want: 2, previous: 0},
		{name: "remove", arg: "0", want: 0, previous: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			var buf bytes.Buffer
			format := printer.JSON

			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&buf)

			org := "planetscale"
			db := "planetscale"
			branch := "main"
			keyspace := "sharded"

			ts := time.Now()
			readOnly := tt.want
			previousReadOnly := tt.previous

			krr := &ps.KeyspaceResizeRequest{
				ID:                       "wantid",
				State:                    "pending",
				ReadOnlyReplicas:         &readOnly,
				PreviousReadOnlyReplicas: &previousReadOnly,
				CreatedAt:                ts,
				UpdatedAt:                ts,
			}

			svc := &mock.KeyspacesService{
				ResizeFn: func(ctx context.Context, req *ps.ResizeKeyspaceRequest) (*ps.KeyspaceResizeRequest, error) {
					c.Assert(req.Database, qt.Equals, db)
					c.Assert(req.Organization, qt.Equals, org)
					c.Assert(req.Branch, qt.Equals, branch)
					c.Assert(req.Keyspace, qt.Equals, keyspace)
					c.Assert(req.ExtraReplicas, qt.IsNil)
					c.Assert(req.ClusterSize, qt.IsNil)
					c.Assert(req.ReadOnlyReplicas, qt.IsNotNil)
					c.Assert(*req.ReadOnlyReplicas, qt.Equals, tt.want)

					body, err := json.Marshal(req)
					c.Assert(err, qt.IsNil)
					c.Assert(string(body), qt.Contains, fmt.Sprintf(`"rdonly_replicas":%d`, tt.want))

					return krr, nil
				},
			}

			ch := &cmdutil.Helper{
				Printer: p,
				Config: &config.Config{
					Organization: org,
				},
				Client: func() (*ps.Client, error) {
					return &ps.Client{
						Keyspaces: svc,
					}, nil
				},
			}

			cmd := ResizeCmd(ch)
			cmd.SetArgs([]string{db, branch, keyspace, "--rdonly-replicas", tt.arg})
			err := cmd.Execute()
			c.Assert(err, qt.IsNil)
			c.Assert(svc.ResizeFnInvoked, qt.IsTrue)
			c.Assert(buf.String(), qt.JSONEquals, krr)
		})
	}
}
