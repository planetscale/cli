package backup

import (
	"bytes"
	"context"
	"net/url"
	"testing"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"

	qt "github.com/frankban/quicktest"
)

func TestBackup_ListCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	branch := "development"

	resp := []*ps.Backup{
		{Name: "foo"},
		{Name: "bar"},
	}

	svc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, _ ...ps.ListOption) ([]*ps.Backup, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			c.Assert(req.Branch, qt.Equals, branch)

			return resp, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Backups: svc,
			}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{db, branch})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListFnInvoked, qt.IsTrue)

	backups := []*Backup{
		{
			Name: "foo",
			orig: resp[0],
		},
		{
			Name: "bar",
			orig: resp[1],
		},
	}

	c.Assert(buf.String(), qt.JSONEquals, backups)
}

func TestBackup_ListCmdPagination(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.Human
	p := printer.NewPrinter(&format)
	p.SetHumanOutput(&buf)

	svc := &mock.BackupsService{
		ListFn: func(ctx context.Context, req *ps.ListBackupsRequest, opts ...ps.ListOption) ([]*ps.Backup, error) {
			lo := &ps.ListOptions{URLValues: &url.Values{}}
			for _, opt := range opts {
				c.Assert(opt(lo), qt.IsNil)
			}
			c.Assert(lo.URLValues.Get("page"), qt.Equals, "2")
			c.Assert(lo.URLValues.Get("per_page"), qt.Equals, "50")

			return nil, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Backups: svc}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"planetscale", "development", "--page", "2", "--per-page", "50"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.Contains, "No backups found on this page.")
}
