package keyspace

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func strPtr(s string) *string { return &s }

func TestKeyspace_ShardListCmd(t *testing.T) {
	ts := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	shards := []*ps.KeyspaceShard{
		{
			ID:                          "-80",
			KeyRange:                    "-80",
			OverrideClusterSize:         strPtr("PS_20"),
			EffectiveClusterSize:        "PS_20",
			EffectiveClusterDisplayName: "PS-20",
			HasOverride:                 true,
			ActiveResize:                false,
			CreatedAt:                   ts,
			UpdatedAt:                   ts,
		},
		{
			ID:                          "80-",
			KeyRange:                    "80-",
			OverrideClusterSize:         nil,
			EffectiveClusterSize:        "PS_10",
			EffectiveClusterDisplayName: "PS-10",
			HasOverride:                 false,
			ActiveResize:                true,
			CreatedAt:                   ts,
			UpdatedAt:                   ts,
		},
	}

	t.Run("json", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		svc := &mock.KeyspacesService{
			ListShardsFn: func(ctx context.Context, req *ps.ListKeyspaceShardsRequest) ([]*ps.KeyspaceShard, error) {
				c.Assert(req.Organization, qt.Equals, "planetscale")
				c.Assert(req.Database, qt.Equals, "mydb")
				c.Assert(req.Branch, qt.Equals, "main")
				c.Assert(req.Keyspace, qt.Equals, "sharded")
				return shards, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardListCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(svc.ListShardsFnInvoked, qt.IsTrue)
		c.Assert(buf.String(), qt.JSONEquals, shards)
	})

	t.Run("human and csv", func(t *testing.T) {
		for _, format := range []printer.Format{printer.Human, printer.CSV} {
			c := qt.New(t)
			var buf bytes.Buffer
			f := format
			p := printer.NewPrinter(&f)
			p.SetResourceOutput(&buf)

			svc := &mock.KeyspacesService{
				ListShardsFn: func(ctx context.Context, req *ps.ListKeyspaceShardsRequest) ([]*ps.KeyspaceShard, error) {
					return shards, nil
				},
			}

			ch := &cmdutil.Helper{
				Printer: p,
				Config:  &config.Config{Organization: "planetscale"},
				Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
			}

			cmd := ShardListCmd(ch)
			cmd.SetArgs([]string{"mydb", "main", "sharded"})
			c.Assert(cmd.Execute(), qt.IsNil)
			c.Assert(buf.String(), qt.Contains, "-80")
			c.Assert(buf.String(), qt.Contains, "PS-20")
			c.Assert(buf.String(), qt.Contains, "80-")
			c.Assert(buf.String(), qt.Contains, "PS-10")
		}
	})
}

func TestKeyspace_ShardEnableCmd(t *testing.T) {
	c := qt.New(t)
	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	ts := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	shards := []*ps.KeyspaceShard{
		{
			ID:                          "-80",
			KeyRange:                    "-80",
			EffectiveClusterSize:        "PS_10",
			EffectiveClusterDisplayName: "PS-10",
			CreatedAt:                   ts,
			UpdatedAt:                   ts,
		},
	}

	svc := &mock.KeyspacesService{
		EnablePerShardSizingFn: func(ctx context.Context, req *ps.EnableKeyspacePerShardSizingRequest) ([]*ps.KeyspaceShard, error) {
			c.Assert(req.Organization, qt.Equals, "planetscale")
			c.Assert(req.Database, qt.Equals, "mydb")
			c.Assert(req.Branch, qt.Equals, "main")
			c.Assert(req.Keyspace, qt.Equals, "sharded")
			return shards, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
	}

	cmd := ShardEnableCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "sharded"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.EnablePerShardSizingFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, shards)
}

func TestKeyspace_ShardResizeCmd(t *testing.T) {
	ts := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

	t.Run("single shard with leading dash key range", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		want := &ps.KeyspaceShardResizeRequest{
			ID:                         "resize-1",
			State:                      "pending",
			KeyRange:                   "-80",
			ClusterSize:                strPtr("PS_20"),
			ClusterDisplayName:         strPtr("PS-20"),
			PreviousClusterSize:        strPtr("PS_10"),
			PreviousClusterDisplayName: strPtr("PS-10"),
			CreatedAt:                  ts,
			UpdatedAt:                  ts,
		}

		svc := &mock.KeyspacesService{
			CreateShardResizeFn: func(ctx context.Context, req *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				c.Assert(req.KeyRange, qt.Equals, "-80")
				c.Assert(req.ClusterSize, qt.IsNotNil)
				c.Assert(*req.ClusterSize, qt.Equals, "PS_20")
				c.Assert(req.Reset, qt.IsFalse)
				return want, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "--shard", "-80", "--cluster-size", "PS_20"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(svc.CreateShardResizeFnInvoked, qt.IsTrue)
		c.Assert(buf.String(), qt.JSONEquals, want)
	})

	t.Run("multiple shards deduplicated", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		var gotRanges []string
		svc := &mock.KeyspacesService{
			CreateShardResizeFn: func(ctx context.Context, req *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				gotRanges = append(gotRanges, req.KeyRange)
				return &ps.KeyspaceShardResizeRequest{
					ID:        "resize-" + req.KeyRange,
					State:     "pending",
					KeyRange:  req.KeyRange,
					CreatedAt: ts,
					UpdatedAt: ts,
				}, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "--shard", "-80", "--shard", "80-", "--shard", "-80", "--cluster-size", "PS_20"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(gotRanges, qt.DeepEquals, []string{"-80", "80-"})
		c.Assert(buf.String(), qt.Contains, `"resize--80"`)
		c.Assert(buf.String(), qt.Contains, `"resize-80-"`)
	})

	t.Run("later shard failure reports created resizes", func(t *testing.T) {
		c := qt.New(t)
		format := printer.JSON
		svc := &mock.KeyspacesService{
			CreateShardResizeFn: func(ctx context.Context, req *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				if req.KeyRange == "80-" {
					return nil, errors.New("boom")
				}
				return &ps.KeyspaceShardResizeRequest{ID: "resize-" + req.KeyRange, KeyRange: req.KeyRange}, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: printer.NewPrinter(&format),
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "--shard", "-80", "--shard", "80-", "--cluster-size", "PS_20"})
		err := cmd.Execute()
		c.Assert(err, qt.ErrorMatches, `.*created shard resizes for -80 \(resize--80\) before shard 80- failed.*`)
	})

	t.Run("reset shard to keyspace size", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		svc := &mock.KeyspacesService{
			CreateShardResizeFn: func(ctx context.Context, req *ps.CreateKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				c.Assert(req.KeyRange, qt.Equals, "-80")
				c.Assert(req.ClusterSize, qt.IsNil)
				c.Assert(req.Reset, qt.IsTrue)
				return &ps.KeyspaceShardResizeRequest{
					ID:        "resize-reset",
					State:     "pending",
					KeyRange:  "-80",
					Reset:     true,
					CreatedAt: ts,
					UpdatedAt: ts,
				}, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "--shard", "-80", "--reset"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(svc.CreateShardResizeFnInvoked, qt.IsTrue)
		c.Assert(buf.String(), qt.Contains, `"reset": true`)
	})

	t.Run("validation errors", func(t *testing.T) {
		cases := []struct {
			name    string
			args    []string
			wantErr string
		}{
			{
				name:    "missing shard",
				args:    []string{"mydb", "main", "sharded", "--cluster-size", "PS_20"},
				wantErr: "at least one --shard key range is required",
			},
			{
				name:    "missing cluster-size and reset",
				args:    []string{"mydb", "main", "sharded", "--shard", "-80"},
				wantErr: "either --cluster-size or --reset must be specified",
			},
			{
				name:    "both cluster-size and reset",
				args:    []string{"mydb", "main", "sharded", "--shard", "-80", "--cluster-size", "PS_20", "--reset"},
				wantErr: "--cluster-size and --reset cannot both be specified",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c := qt.New(t)
				format := printer.JSON
				ch := &cmdutil.Helper{
					Printer: printer.NewPrinter(&format),
					Config:  &config.Config{Organization: "planetscale"},
					Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: &mock.KeyspacesService{}}, nil },
				}
				cmd := ShardResizeCmd(ch)
				cmd.SetArgs(tc.args)
				err := cmd.Execute()
				c.Assert(err, qt.ErrorMatches, ".*"+tc.wantErr+".*")
			})
		}
	})
}

func TestKeyspace_ShardResizeListShowCancel(t *testing.T) {
	ts := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	resize := &ps.KeyspaceShardResizeRequest{
		ID:                         "resize-1",
		State:                      "pending",
		KeyRange:                   "-80",
		ClusterSize:                strPtr("PS_20"),
		ClusterDisplayName:         strPtr("PS-20"),
		PreviousClusterSize:        strPtr("PS_10"),
		PreviousClusterDisplayName: strPtr("PS-10"),
		CreatedAt:                  ts,
		UpdatedAt:                  ts,
	}

	t.Run("list with shard filter", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		svc := &mock.KeyspacesService{
			ListShardResizesFn: func(ctx context.Context, req *ps.ListKeyspaceShardResizesRequest) ([]*ps.KeyspaceShardResizeRequest, error) {
				c.Assert(req.KeyRange, qt.Equals, "-80")
				return []*ps.KeyspaceShardResizeRequest{resize}, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeListCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "--shard", "-80"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(buf.String(), qt.JSONEquals, []*ps.KeyspaceShardResizeRequest{resize})
	})

	t.Run("show", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		svc := &mock.KeyspacesService{
			GetShardResizeFn: func(ctx context.Context, req *ps.GetKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				c.Assert(req.ID, qt.Equals, "resize-1")
				return resize, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeShowCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "resize-1"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(buf.String(), qt.JSONEquals, resize)
	})

	t.Run("cancel", func(t *testing.T) {
		c := qt.New(t)
		var buf bytes.Buffer
		format := printer.JSON
		p := printer.NewPrinter(&format)
		p.SetResourceOutput(&buf)

		canceled := *resize
		canceled.State = "canceled"

		svc := &mock.KeyspacesService{
			CancelShardResizeFn: func(ctx context.Context, req *ps.CancelKeyspaceShardResizeRequest) (*ps.KeyspaceShardResizeRequest, error) {
				c.Assert(req.ID, qt.Equals, "resize-1")
				return &canceled, nil
			},
		}

		ch := &cmdutil.Helper{
			Printer: p,
			Config:  &config.Config{Organization: "planetscale"},
			Client:  func() (*ps.Client, error) { return &ps.Client{Keyspaces: svc}, nil },
		}

		cmd := ShardResizeCancelCmd(ch)
		cmd.SetArgs([]string{"mydb", "main", "sharded", "resize-1"})
		c.Assert(cmd.Execute(), qt.IsNil)
		c.Assert(buf.String(), qt.JSONEquals, &canceled)
	})
}
