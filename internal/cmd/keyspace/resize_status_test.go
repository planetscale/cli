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

func TestKeyspace_ResizeStatusCmdHumanReadOnlyReplicas(t *testing.T) {
	zero, one, three := uint(0), uint(1), uint(3)

	// Columns after STATE: previous replicas, replicas, extra replicas (all 0),
	// then rdonly and previous rdonly. An unset rdonly count shows n/a, not 0.
	tests := []struct {
		name     string
		rdonly   *uint
		previous uint
		wantRow  string
	}{
		{name: "set", rdonly: &three, previous: 1, wantRow: `\s+pending\s+0\s+0\s+0\s+3\s+1\s`},
		{name: "unset", rdonly: nil, previous: 3, wantRow: `\s+pending\s+0\s+0\s+0\s+n/a\s+3\s`},
		{name: "zero", rdonly: &zero, previous: 3, wantRow: `\s+pending\s+0\s+0\s+0\s+0\s+3\s`},
		{name: "previous zero", rdonly: &one, previous: 0, wantRow: `\s+pending\s+0\s+0\s+0\s+1\s+0\s`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			var buf bytes.Buffer
			format := printer.Human

			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&buf)

			krr := &ps.KeyspaceResizeRequest{
				ID:                       "wantid",
				State:                    "pending",
				ReadOnlyReplicas:         tt.rdonly,
				PreviousReadOnlyReplicas: tt.previous,
				CreatedAt:                time.Now(),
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
			c.Assert(buf.String(), qt.Matches, `(?s).*RDONLY REPLICAS.*PREVIOUS RDONLY REPLICAS.*\n`+tt.wantRow+`.*`)
		})
	}
}
