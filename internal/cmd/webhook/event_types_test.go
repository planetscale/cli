package webhook

import (
	"bytes"
	"context"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func TestWebhook_EventTypesCmd_Organization(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	eventTypes := []*ps.WebhookEventType{
		{
			Name:          "branch.ready",
			Description:   "A branch is ready to use.",
			DatabaseKinds: []string{"mysql", "postgresql"},
		},
		{
			Name:          "deploy_request.opened",
			Description:   "A deploy request has been opened.",
			DatabaseKinds: []string{"mysql"},
		},
	}

	svc := &mock.WebhooksService{
		ListOrganizationEventTypesFn: func(ctx context.Context, req *ps.ListOrganizationWebhookEventTypesRequest) ([]*ps.WebhookEventType, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return eventTypes, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Webhooks: svc,
			}, nil
		},
	}

	cmd := EventTypesCmd(ch)
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListOrganizationEventTypesFnInvoked, qt.IsTrue)
	c.Assert(svc.ListEventTypesFnInvoked, qt.IsFalse)

	res := []*orgWebhookEventType{
		{orig: eventTypes[0]},
		{orig: eventTypes[1]},
	}
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestWebhook_EventTypesCmd_Database(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "mydb"
	eventTypes := []*ps.WebhookEventType{
		{Name: "branch.ready", Description: "A branch is ready to use."},
		{Name: "backup.succeeded", Description: "A backup completed successfully."},
	}

	svc := &mock.WebhooksService{
		ListEventTypesFn: func(ctx context.Context, req *ps.ListWebhookEventTypesRequest) ([]*ps.WebhookEventType, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			return eventTypes, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Webhooks: svc,
			}, nil
		},
	}

	cmd := EventTypesCmd(ch)
	cmd.SetArgs([]string{db})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListEventTypesFnInvoked, qt.IsTrue)
	c.Assert(svc.ListOrganizationEventTypesFnInvoked, qt.IsFalse)

	res := []*databaseWebhookEventType{
		{orig: eventTypes[0]},
		{orig: eventTypes[1]},
	}
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestWebhook_EventTypesCmd_OrganizationNotFound(t *testing.T) {
	c := qt.New(t)

	org := "missing-org"
	svc := &mock.WebhooksService{
		ListOrganizationEventTypesFn: func(ctx context.Context, req *ps.ListOrganizationWebhookEventTypesRequest) ([]*ps.WebhookEventType, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	format := printer.Human
	p := printer.NewPrinter(&format)
	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Webhooks: svc,
			}, nil
		},
	}

	cmd := EventTypesCmd(ch)
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "does not exist")
}

func TestWebhook_EventTypesCmd_DatabaseNotFound(t *testing.T) {
	c := qt.New(t)

	org := "planetscale"
	db := "missing-db"
	svc := &mock.WebhooksService{
		ListEventTypesFn: func(ctx context.Context, req *ps.ListWebhookEventTypesRequest) ([]*ps.WebhookEventType, error) {
			return nil, &ps.Error{Code: ps.ErrNotFound}
		},
	}

	format := printer.Human
	p := printer.NewPrinter(&format)
	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Webhooks: svc,
			}, nil
		},
	}

	cmd := EventTypesCmd(ch)
	cmd.SetArgs([]string{db})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "does not exist")
}
