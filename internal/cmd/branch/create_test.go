package branch

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	"github.com/planetscale/cli/internal/printer"

	qt "github.com/frankban/quicktest"
	ps "github.com/planetscale/cli/internal/planetscale"
)

func TestBranch_CreateCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.DatabaseBranch{Name: branch}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.ClusterSize, qt.Equals, "PS_DEV")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithWaitPrintsReadyBranch(t *testing.T) {
	t.Parallel()
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	pending := &ps.DatabaseBranch{Name: branch, Ready: false}
	ready := &ps.DatabaseBranch{Name: branch, Ready: true}

	branchSvc := &mock.DatabaseBranchesService{
		CreateFn: func(_ context.Context, _ *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			return pending, nil
		},
		GetFn: func(_ context.Context, req *ps.GetDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetDatabaseBranchRequest{
				Organization: org,
				Database:     db,
				Branch:       branch,
			})
			return ready, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(_ context.Context, _ *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineMySQL}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases:        dbSvc,
				DatabaseBranches: branchSvc,
			}, nil
		},
	}
	debug := false
	ch.SetDebug(&debug)

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--wait"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(branchSvc.GetFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, ready)
}

func TestBranch_CreatePostgresCmdWithWaitPrintsReadyBranch(t *testing.T) {
	t.Parallel()
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	pending := &ps.PostgresBranch{Name: branch, Kind: "postgresql", Ready: false}
	ready := &ps.PostgresBranch{Name: branch, Kind: "postgresql", Ready: true}

	branchSvc := &mock.PostgresBranchesService{
		CreateFn: func(_ context.Context, _ *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			return pending, nil
		},
		GetFn: func(_ context.Context, req *ps.GetPostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetPostgresBranchRequest{
				Organization: org,
				Database:     db,
				Branch:       branch,
			})
			return ready, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(_ context.Context, _ *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEnginePostgres}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases:        dbSvc,
				PostgresBranches: branchSvc,
			}, nil
		},
	}
	debug := false
	ch.SetDebug(&debug)

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--wait"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(branchSvc.GetFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, ready)
}

func TestBranch_CreateCmdWithRestore(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.DatabaseBranch{Name: branch}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.BackupID, qt.Equals, "somebackupid")
			c.Assert(req.ClusterSize, qt.Equals, "PS-20")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--restore", "somebackupid", "--cluster-size", "PS-20"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithRestoreNoSize(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.DatabaseBranch{Name: branch}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.BackupID, qt.Equals, "somebackupid")
			c.Assert(req.ClusterSize, qt.Equals, "PS-10")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--restore", "somebackupid"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithSeedData(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.DatabaseBranch{Name: branch}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.SeedData, qt.Equals, "last_successful_backup")
			c.Assert(req.ClusterSize, qt.Equals, "PS-10")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--seed-data"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithMajorVersion(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.MajorVersion, qt.Equals, "17")
			c.Assert(req.MinorVersion, qt.Equals, "")
			c.Assert(req.ClusterName, qt.Equals, "PS_DEV")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--major-version", "17"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdNekiOmitsDefaultClusterSize(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.ParentBranch, qt.Equals, "main")
			c.Assert(req.ClusterName, qt.Equals, "")
			c.Assert(req.MajorVersion, qt.Equals, "18")
			c.Assert(req.MinorVersion, qt.Equals, "3")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--from", "main", "--major-version", "18", "--minor-version", "3"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdRejectsUnsupportedMinorVersion(t *testing.T) {
	tests := []struct {
		name string
		kind ps.DatabaseEngine
		args []string
		want string
	}{
		{"missing major", ps.DatabaseEngineNeki, nil, "--major-version is required with --minor-version"},
		{"PostgreSQL", ps.DatabaseEnginePostgres, []string{"--major-version", "18"}, "--minor-version is only supported for Neki branches"},
		{"Vitess", ps.DatabaseEngineMySQL, []string{"--major-version", "18"}, "--minor-version is only supported for Neki branches"},
		{"backup restore", ps.DatabaseEngineNeki, []string{"--major-version", "18", "--restore", "backup"}, `.*\[minor-version restore\].*`},
		{"point-in-time restore", ps.DatabaseEngineNeki, []string{"--major-version", "18", "--restore-point", "2026-12-14T16:00:00Z"}, `.*\[minor-version restore-point\].*`},
		{"seed data", ps.DatabaseEngineNeki, []string{"--major-version", "18", "--seed-data"}, `.*\[minor-version seed-data\].*`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			format := printer.JSON
			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&bytes.Buffer{})
			cmd := CreateCmd(&cmdutil.Helper{
				Config:  &config.Config{Organization: "planetscale"},
				Printer: p,
				Client: func() (*ps.Client, error) {
					return &ps.Client{Databases: &mock.DatabaseService{
						GetFn: func(context.Context, *ps.GetDatabaseRequest) (*ps.Database, error) {
							return &ps.Database{Kind: tt.kind}, nil
						},
					}}, nil
				},
			})
			cmd.SetArgs(append([]string{"db", "dev", "--minor-version", "3"}, tt.args...))
			c.Assert(cmd.Execute(), qt.ErrorMatches, tt.want)
		})
	}
}

func TestBranch_CreateCmdNekiRespectsClusterSize(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.ClusterName, qt.Equals, "PS_10_AWS_ARM_NEKI")

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--from", "main", "--cluster-size", "PS_10_AWS_ARM_NEKI"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdNekiNormalizesClusterSize(t *testing.T) {
	c := qt.New(t)

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.ClusterName, qt.Equals, "PS_10_AWS_ARM_NEKI")
			return &ps.PostgresBranch{Name: "development"}, nil
		},
	}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}
	format := printer.JSON
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{PostgresBranches: svc, Databases: dbSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "development", "--from", "main", "--cluster-size", "PS-10-AWS-ARM-NEKI"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmdNekiWithWaitPrintsReadyBranch(t *testing.T) {
	t.Parallel()
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	pending := &ps.PostgresBranch{Name: branch, Kind: "neki", Ready: false}
	ready := &ps.PostgresBranch{Name: branch, Kind: "neki", Ready: true}

	branchSvc := &mock.PostgresBranchesService{
		CreateFn: func(_ context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Name, qt.Equals, branch)
			return pending, nil
		},
		GetFn: func(_ context.Context, req *ps.GetPostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetPostgresBranchRequest{
				Organization: org,
				Database:     db,
				Branch:       branch,
			})
			return ready, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(_ context.Context, _ *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases:        dbSvc,
				PostgresBranches: branchSvc,
			}, nil
		},
	}
	debug := false
	ch.SetDebug(&debug)

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--wait"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(branchSvc.GetFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, ready)
}

func TestBranch_CreateCmdWithStorageMySQLError(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Fatal("CreateFn should not be called for MySQL with storage flags")
			return nil, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--min-storage", "10737418240"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err, qt.ErrorMatches, ".*only supported for PostgreSQL.*")
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestBranch_CreateCmdWithStorage(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Storage, qt.IsNotNil)
			c.Assert(req.Storage.MinimumStorageBytes, qt.IsNotNil)
			c.Assert(*req.Storage.MinimumStorageBytes, qt.Equals, int64(10737418240))
			c.Assert(req.Storage.MaximumStorageBytes, qt.IsNotNil)
			c.Assert(*req.Storage.MaximumStorageBytes, qt.Equals, int64(107374182400))

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--min-storage", "10737418240", "--max-storage", "107374182400"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithRestoreStoragePerformance(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.BackupID, qt.Equals, "backup-id")
			c.Assert(req.Storage, qt.IsNotNil)
			c.Assert(req.Storage.MinimumStorageBytes, qt.IsNil)
			c.Assert(req.Storage.MaximumStorageBytes, qt.IsNil)
			c.Assert(req.Storage.StorageIOPS, qt.IsNotNil)
			c.Assert(*req.Storage.StorageIOPS, qt.Equals, int64(3000))
			c.Assert(req.Storage.StorageThroughputMiBs, qt.IsNotNil)
			c.Assert(*req.Storage.StorageThroughputMiBs, qt.Equals, int64(125))

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEnginePostgres}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--restore", "backup-id", "--storage-iops", "3000", "--storage-throughput", "125"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdRejectsStoragePerformanceWithoutRestore(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "iops", args: []string{"planetscale", "development", "--storage-iops", "3000"}},
		{name: "throughput", args: []string{"planetscale", "development", "--storage-throughput", "125"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			cmd := CreateCmd(&cmdutil.Helper{})
			cmd.SetArgs(tt.args)

			c.Assert(cmd.Execute(), qt.ErrorMatches, ".*--storage-iops and --storage-throughput can only be used with a PostgreSQL backup restore or point-in-time recovery.*")
		})
	}
}

func TestBranch_CreateCmd_ServiceTokenAuthError(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	// Mock service that returns 404 for branch creation
	branchSvc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	// Mock organization service that returns error for auth check (simulating invalid service token)
	orgSvc := &mock.OrganizationsService{
		ListFn: func(ctx context.Context) ([]*ps.Organization, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization:   org,
			ServiceTokenID: "test-token-id",
			ServiceToken:   "test-token",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: branchSvc,
				Organizations:    orgSvc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "Authentication failed")
	c.Assert(err.Error(), qt.Contains, "service token appears to be invalid")
	c.Assert(err.Error(), qt.Contains, "Service tokens can be provided in two ways")
	c.Assert(branchSvc.CreateFnInvoked, qt.IsTrue)
	c.Assert(orgSvc.ListFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmd_GenuineNotFound(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "nonexistent"
	branch := "development"

	// Mock service that returns 404 for branch creation
	branchSvc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	// Mock organization service that succeeds (simulating valid service token)
	orgSvc := &mock.OrganizationsService{
		ListFn: func(ctx context.Context) ([]*ps.Organization, error) {
			return []*ps.Organization{{Name: org}}, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization:   org,
			ServiceTokenID: "valid-token-id",
			ServiceToken:   "valid-token",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: branchSvc,
				Organizations:    orgSvc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "does not exist")
	c.Assert(err.Error(), qt.Contains, "service token for authentication")
	c.Assert(err.Error(), qt.Contains, "create_branch")
	c.Assert(err.Error(), qt.Not(qt.Contains), "Authentication failed")
	c.Assert(branchSvc.CreateFnInvoked, qt.IsTrue)
	c.Assert(orgSvc.ListFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmd_OrgNotFound(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "nonexistent-org"
	db := "planetscale"
	branch := "development"

	orgSvc := &mock.OrganizationsService{
		GetFn: func(ctx context.Context, req *ps.GetOrganizationRequest) (*ps.Organization, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: orgSvc,
				Databases:     dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "organization "+org+" does not exist")
	c.Assert(err.Error(), qt.Not(qt.Contains), branch)
	c.Assert(orgSvc.GetFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmd_SourceDatabaseNotFound(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "nonexistent-db"
	branch := "development"

	orgSvc := &mock.OrganizationsService{
		GetFn: func(ctx context.Context, req *ps.GetOrganizationRequest) (*ps.Organization, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Organization{Name: org}, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: orgSvc,
				Databases:     dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "source database "+db+" does not exist in organization "+org)
	c.Assert(err.Error(), qt.Not(qt.Contains), branch)
	c.Assert(orgSvc.GetFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmdWithRestorePoint(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"
	parentBranch := "main"
	restorePoint := "2023-01-01T00:00:00Z"
	backupID := "backup-id"

	res := &ps.PostgresBranch{Name: branch}

	backupSvc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, _ ...ps.ListOption) ([]*ps.Backup, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Branch, qt.Equals, parentBranch)
			c.Assert(req.State, qt.Equals, "success")
			c.Assert(req.To, qt.Equals, "2023-01-01T00:00:59.999Z")

			return []*ps.Backup{{
				PublicID:    backupID,
				State:       "success",
				CompletedAt: time.Date(2022, time.December, 31, 23, 0, 0, 0, time.UTC),
			}}, nil
		},
	}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.Name, qt.Equals, branch)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.RestorePoint, qt.Equals, restorePoint)
			c.Assert(req.ParentBranch, qt.Equals, parentBranch)
			c.Assert(req.BackupID, qt.Equals, backupID)
			c.Assert(req.ClusterName, qt.Equals, "PS-10")
			c.Assert(req.Replicas, qt.IsNotNil)
			c.Assert(*req.Replicas, qt.Equals, 3)

			return res, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Organization, qt.Equals, org)
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
				Backups:          backupSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--from", parentBranch, "--restore-point", restorePoint, "--replicas", "3"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(backupSvc.ListFnInvoked, qt.IsTrue)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdWithRestorePointRequiresFrom(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Databases: dbSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "development", "--restore-point", "2023-01-01T00:00:00Z"})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, ".*--from is required when using --restore-point without --restore.*")
}

func TestBranch_CreateCmdWithRestoreAndRestorePoint(t *testing.T) {
	c := qt.New(t)

	org := "planetscale"
	db := "planetscale"
	branch := "development"
	parentBranch := "main"
	restorePoint := "2023-01-01T00:00:00Z"
	backupID := "explicit-backup"

	format := printer.JSON
	p := printer.NewPrinter(&format)

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.RestorePoint, qt.Equals, restorePoint)
			c.Assert(req.ParentBranch, qt.Equals, parentBranch)
			c.Assert(req.BackupID, qt.Equals, backupID)

			return &ps.PostgresBranch{Name: branch}, nil
		},
	}

	backupSvc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, _ ...ps.ListOption) ([]*ps.Backup, error) {
			c.Fatal("List should not be called when --restore is provided with --restore-point")
			return nil, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
				Backups:          backupSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--from", parentBranch, "--restore", backupID, "--restore-point", restorePoint})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(backupSvc.ListFnInvoked, qt.IsFalse)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmdWithRestoreAndRestorePointWithoutFrom(t *testing.T) {
	c := qt.New(t)

	org := "planetscale"
	db := "planetscale"
	branch := "development"
	restorePoint := "2023-01-01T00:00:00Z"
	backupID := "explicit-backup"

	format := printer.JSON
	p := printer.NewPrinter(&format)

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.RestorePoint, qt.Equals, restorePoint)
			c.Assert(req.ParentBranch, qt.Equals, "")
			c.Assert(req.BackupID, qt.Equals, backupID)

			return &ps.PostgresBranch{Name: branch}, nil
		},
	}

	backupSvc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, _ ...ps.ListOption) ([]*ps.Backup, error) {
			c.Fatal("List should not be called when --restore is provided with --restore-point")
			return nil, nil
		},
	}

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "postgresql"}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				PostgresBranches: svc,
				Databases:        dbSvc,
				Backups:          backupSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--restore", backupID, "--restore-point", restorePoint})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(backupSvc.ListFnInvoked, qt.IsFalse)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
}

func TestBranch_CreateCmdWithRestorePointMySQLError(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "mysql"}, nil
		},
	}

	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Fatal("CreateFn should not be called for MySQL with --restore-point")
			return nil, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				DatabaseBranches: svc,
				Databases:        dbSvc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, branch, "--region", "us-east", "--restore-point", "2023-01-01T00:00:00Z"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err, qt.ErrorMatches, ".*only supported for PostgreSQL.*")
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestBranch_CreateCmdWithPostgresReplicas(t *testing.T) {
	zero := 0
	two := 2
	tests := []struct {
		name         string
		args         []string
		wantReplicas *int
		wantBackupID string
	}{
		{name: "restore omitted", args: []string{"planetscale", "restored", "--restore", "backup-id"}, wantBackupID: "backup-id"},
		{name: "restore explicit zero", args: []string{"planetscale", "restored", "--restore", "backup-id", "--replicas", "0"}, wantReplicas: &zero, wantBackupID: "backup-id"},
		{name: "ordinary branch", args: []string{"planetscale", "development", "--replicas", "2"}, wantReplicas: &two},
		{name: "ordinary explicit zero", args: []string{"planetscale", "development", "--replicas", "0"}, wantReplicas: &zero},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			var buf bytes.Buffer
			format := printer.JSON
			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&buf)

			res := &ps.PostgresBranch{Name: tt.args[1]}
			svc := &mock.PostgresBranchesService{
				CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
					c.Assert(req.BackupID, qt.Equals, tt.wantBackupID)
					if tt.wantReplicas == nil {
						c.Assert(req.Replicas, qt.IsNil)
					} else {
						c.Assert(req.Replicas, qt.IsNotNil)
						c.Assert(*req.Replicas, qt.Equals, *tt.wantReplicas)
					}
					return res, nil
				},
			}
			dbSvc := &mock.DatabaseService{
				GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
					return &ps.Database{Kind: ps.DatabaseEnginePostgres}, nil
				},
			}
			ch := &cmdutil.Helper{
				Printer: p,
				Config:  &config.Config{Organization: "planetscale"},
				Client: func() (*ps.Client, error) {
					return &ps.Client{Databases: dbSvc, PostgresBranches: svc}, nil
				},
			}

			cmd := CreateCmd(ch)
			cmd.SetArgs(tt.args)

			c.Assert(cmd.Execute(), qt.IsNil)
			c.Assert(svc.CreateFnInvoked, qt.IsTrue)
			c.Assert(buf.String(), qt.JSONEquals, res)
		})
	}
}

func TestBranch_CreateCmdRejectsRestoreReplicasForMySQL(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineMySQL}, nil
		},
	}
	svc := &mock.DatabaseBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseBranchRequest) (*ps.DatabaseBranch, error) {
			c.Fatal("CreateFn should not be called for MySQL with --replicas")
			return nil, nil
		},
	}
	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Databases: dbSvc, DatabaseBranches: svc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "restored", "--restore", "backup-id", "--replicas", "2"})

	c.Assert(cmd.Execute(), qt.ErrorMatches, ".*--replicas is only supported for PostgreSQL.*")
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestBranch_CreateCmdPropagatesReplicaValidationError(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	validationErr := errors.New("replica count is not valid for the selected cluster size")
	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			return nil, validationErr
		},
	}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEnginePostgres}, nil
		},
	}
	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Databases: dbSvc, PostgresBranches: svc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "restored", "--restore", "backup-id", "--replicas", "1"})

	c.Assert(cmd.Execute(), qt.Equals, validationErr)
}

func TestBranch_CreateCmdNekiRestoreWithSizes(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "restored"
	replicas := 2
	replicasPerCell := 1
	res := &ps.PostgresBranch{Name: branch}

	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.BackupID, qt.Equals, "somebackupid")
			c.Assert(req.ClusterName, qt.Equals, "")
			c.Assert(req.ConfigurationProfileSizes, qt.DeepEquals, []ps.ConfigurationProfileSize{
				{Name: "default", ClusterSize: "PS_40", Replicas: &replicas},
			})
			c.Assert(req.RouterSizes, qt.DeepEquals, []ps.RouterSize{
				{Name: "default", RouterSize: "NKR_20", ReplicasPerCell: &replicasPerCell},
			})
			return res, nil
		},
	}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}
	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{PostgresBranches: svc, Databases: dbSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{
		db, branch, "--restore", "somebackupid",
		"--config-profile", "name=default,cluster-size=PS-40,replicas=2",
		"--router", "name=default,size=NKR-20,replicas-per-cell=1",
	})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdNekiRestorePointWithSizes(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "restored"
	parentBranch := "main"
	restorePoint := "2023-01-01T00:00:00Z"
	backupID := "backup-id"
	replicas := 2
	replicasPerCell := 1
	res := &ps.PostgresBranch{Name: branch}

	backupSvc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, _ ...ps.ListOption) ([]*ps.Backup, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Branch, qt.Equals, parentBranch)
			return []*ps.Backup{{
				PublicID:    backupID,
				State:       "success",
				CompletedAt: time.Date(2022, time.December, 31, 23, 0, 0, 0, time.UTC),
			}}, nil
		},
	}
	svc := &mock.PostgresBranchesService{
		CreateFn: func(ctx context.Context, req *ps.CreatePostgresBranchRequest) (*ps.PostgresBranch, error) {
			c.Assert(req.BackupID, qt.Equals, backupID)
			c.Assert(req.RestorePoint, qt.Equals, restorePoint)
			c.Assert(req.ClusterName, qt.Equals, "")
			c.Assert(req.ConfigurationProfileSizes, qt.DeepEquals, []ps.ConfigurationProfileSize{
				{Name: "default", ClusterSize: "PS_40", Replicas: &replicas},
			})
			c.Assert(req.RouterSizes, qt.DeepEquals, []ps.RouterSize{
				{Name: "default", RouterSize: "NKR_20", ReplicasPerCell: &replicasPerCell},
			})
			return res, nil
		},
	}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}
	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{PostgresBranches: svc, Databases: dbSvc, Backups: backupSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{
		db, branch, "--from", parentBranch, "--restore-point", restorePoint,
		"--config-profile", "name=default,cluster-size=PS-40,replicas=2",
		"--router", "name=default,size=NKR-20,replicas-per-cell=1",
	})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(backupSvc.ListFnInvoked, qt.IsTrue)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestBranch_CreateCmdNekiSizingRequiresRestore(t *testing.T) {
	c := qt.New(t)

	svc := &mock.PostgresBranchesService{}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: ps.DatabaseEngineNeki}, nil
		},
	}
	format := printer.JSON
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{PostgresBranches: svc, Databases: dbSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "development", "--from", "main", "--config-profile", "name=default,replicas=2"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `.*can only be used when restoring a backup`)
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestBranch_CreateCmdMySQLRestoreRejectsNekiSizing(t *testing.T) {
	c := qt.New(t)

	svc := &mock.DatabaseBranchesService{}
	dbSvc := &mock.DatabaseService{
		GetFn: func(ctx context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			return &ps.Database{Kind: "mysql"}, nil
		},
	}
	format := printer.JSON
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{DatabaseBranches: svc, Databases: dbSvc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "development", "--restore", "somebackupid", "--router", "name=default,size=NKR_20"})
	c.Assert(cmd.Execute(), qt.ErrorMatches, `.*only supported for Neki backup restores`)
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}
