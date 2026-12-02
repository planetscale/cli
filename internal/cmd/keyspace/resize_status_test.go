package keyspace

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

func TestKeyspace_ResizeStatusCmd(t *testing.T) {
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
		ResizeStatusFn: func(ctx context.Context, req *ps.KeyspaceResizeStatusRequest) (*ps.KeyspaceResizeRequest, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Branch, qt.Equals, branch)
			c.Assert(req.Keyspace, qt.Equals, keyspace)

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

	cmd := ResizeStatusCmd(ch)
	cmd.SetArgs([]string{db, branch, keyspace})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	c.Assert(svc.ResizeStatusFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, krr)
}

func TestKeyspace_ResizeStatusCmdHumanRdonlyReplicas(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.Human

	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	rdonly := uint(3)
	previousRdonly := uint(1)

	krr := &ps.KeyspaceResizeRequest{
		ID:                     "wantid",
		State:                  "pending",
		RdonlyReplicas:         &rdonly,
		PreviousRdonlyReplicas: &previousRdonly,
		CreatedAt:              time.Now(),
	}

	svc := &mock.KeyspacesService{
		ResizeStatusFn: func(ctx context.Context, req *ps.KeyspaceResizeStatusRequest) (*ps.KeyspaceResizeRequest, error) {
			return krr, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: "planetscale",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Keyspaces: svc,
			}, nil
		},
	}

	cmd := ResizeStatusCmd(ch)
	cmd.SetArgs([]string{"planetscale", "main", "sharded"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	c.Assert(buf.String(), qt.Matches, `(?s).*RDONLY REPLICAS.*PREVIOUS RDONLY REPLICAS.*\n.*\b3\b.*\b1\b.*`)
}

func TestKeyspace_ResizeStatusCmdHumanUnsetRdonlyReplicas(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.Human

	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	previousRdonly := uint(3)

	krr := &ps.KeyspaceResizeRequest{
		ID:                     "wantid",
		State:                  "pending",
		PreviousRdonlyReplicas: &previousRdonly,
		CreatedAt:              time.Now(),
	}

	svc := &mock.KeyspacesService{
		ResizeStatusFn: func(ctx context.Context, req *ps.KeyspaceResizeStatusRequest) (*ps.KeyspaceResizeRequest, error) {
			return krr, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: "planetscale",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Keyspaces: svc,
			}, nil
		},
	}

	cmd := ResizeStatusCmd(ch)
	cmd.SetArgs([]string{"planetscale", "main", "sharded"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNil)
	// The data row must go straight from EXTRA REPLICAS (0) to PREVIOUS RDONLY REPLICAS (3).
	c.Assert(buf.String(), qt.Matches, `(?s).*RDONLY REPLICAS.*\n\s+pending\s+0\s+0\s+0\s+3\s+now.*`)
}
