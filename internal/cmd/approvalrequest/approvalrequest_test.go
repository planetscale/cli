package approvalrequest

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

func testApprovalRequest() *ps.ApprovalRequest {
	return &ps.ApprovalRequest{
		ID:        "apr_1",
		Action:    "delete_database",
		ExpiresAt: time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC),
		CreatedAt: time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC),
		UpdatedAt: time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC),
		Target:    ps.ApprovalRequestTarget{ID: "db_1", Name: "app"},
		Actor:     ps.Actor{ID: "user_1", Name: "Ada"},
	}
}

func TestOrg_List(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.ApprovalRequestsService{
		ListOrganizationFn: func(ctx context.Context, req *ps.ListOrganizationApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
			c.Assert(req.Organization, qt.Equals, "planetscale")
			return []*ps.ApprovalRequest{testApprovalRequest()}, nil
		},
	}

	cmd := OrgCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"list", "--org", "planetscale"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListOrganizationFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.Contains, `"id": "apr_1"`)
}

func TestOrg_Cancel_RequiresForce(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	cmd := OrgCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: &mock.ApprovalRequestsService{}}, nil
		},
	})
	cmd.SetArgs([]string{"cancel", "apr_1", "--org", "planetscale"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "--force")
}

func TestOrg_Cancel(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.ApprovalRequestsService{
		CancelOrganizationFn: func(ctx context.Context, req *ps.CancelOrganizationApprovalRequestRequest) error {
			c.Assert(req.Organization, qt.Equals, "planetscale")
			c.Assert(req.ID, qt.Equals, "apr_1")
			return nil
		},
	}

	cmd := OrgCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"cancel", "apr_1", "--force", "--org", "planetscale"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CancelOrganizationFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.Contains, `"result": "approval request cancelled"`)
}

func TestDatabase_List(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.ApprovalRequestsService{
		ListDatabaseFn: func(ctx context.Context, req *ps.ListDatabaseApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
			c.Assert(req.Database, qt.Equals, "app")
			return []*ps.ApprovalRequest{testApprovalRequest()}, nil
		},
	}

	cmd := DatabaseCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"list", "app"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListDatabaseFnInvoked, qt.IsTrue)
}

func TestDatabase_Cancel(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(new(bytes.Buffer))

	svc := &mock.ApprovalRequestsService{
		CancelDatabaseFn: func(ctx context.Context, req *ps.CancelDatabaseApprovalRequestRequest) error {
			c.Assert(req.Database, qt.Equals, "app")
			c.Assert(req.ID, qt.Equals, "apr_1")
			return nil
		},
	}

	cmd := DatabaseCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"cancel", "app", "apr_1", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CancelDatabaseFnInvoked, qt.IsTrue)
}

func TestKeyspace_ListAndCancel(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(new(bytes.Buffer))

	svc := &mock.ApprovalRequestsService{
		ListKeyspaceFn: func(ctx context.Context, req *ps.ListKeyspaceApprovalRequestsRequest, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
			c.Assert(req.Database, qt.Equals, "app")
			c.Assert(req.Branch, qt.Equals, "main")
			c.Assert(req.Keyspace, qt.Equals, "sharded")
			return []*ps.ApprovalRequest{testApprovalRequest()}, nil
		},
		CancelKeyspaceFn: func(ctx context.Context, req *ps.CancelKeyspaceApprovalRequestRequest) error {
			c.Assert(req.ID, qt.Equals, "apr_1")
			c.Assert(req.Keyspace, qt.Equals, "sharded")
			return nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	}

	list := KeyspaceCmd(ch)
	list.SetArgs([]string{"list", "app", "main", "sharded"})
	c.Assert(list.Execute(), qt.IsNil)
	c.Assert(svc.ListKeyspaceFnInvoked, qt.IsTrue)

	cancel := KeyspaceCmd(ch)
	cancel.SetArgs([]string{"cancel", "app", "main", "sharded", "apr_1", "--force"})
	c.Assert(cancel.Execute(), qt.IsNil)
	c.Assert(svc.CancelKeyspaceFnInvoked, qt.IsTrue)
}

func TestDatabase_ListRejectsExtraArguments(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(new(bytes.Buffer))

	svc := &mock.ApprovalRequestsService{}

	cmd := DatabaseCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"list", "app", "main"})
	c.Assert(cmd.Execute(), qt.IsNotNil)
	c.Assert(svc.ListDatabaseFnInvoked, qt.IsFalse)
	c.Assert(svc.ListKeyspaceFnInvoked, qt.IsFalse)
}

func TestOrg_CancelCSV(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.CSV
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.ApprovalRequestsService{
		CancelOrganizationFn: func(ctx context.Context, req *ps.CancelOrganizationApprovalRequestRequest) error {
			return nil
		},
	}

	cmd := OrgCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{ApprovalRequests: svc}, nil
		},
	})
	cmd.SetArgs([]string{"cancel", "apr_1", "--force", "--org", "planetscale"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(buf.String(), qt.Contains, "apr_1")
}
