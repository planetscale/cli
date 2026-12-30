package database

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

func TestDatabase_EventListCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.EventsService{
		ListFn: func(ctx context.Context, req *ps.ListEventsRequest, opts ...ps.ListOption) ([]*ps.DatabaseEvent, error) {
			c.Assert(req.Organization, qt.Equals, "planetscale")
			c.Assert(req.Database, qt.Equals, "app")
			c.Assert(req.Type, qt.Equals, "branch.ready")
			c.Assert(req.Branch, qt.Equals, "main")
			return []*ps.DatabaseEvent{{
				ID:         "evt_1",
				OccurredAt: time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC),
				Payload:    ps.DatabaseEventPayload{Event: "branch.ready", Organization: "planetscale", Database: "app"},
			}}, nil
		},
	}

	cmd := EventListCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Events: svc}, nil
		},
	})
	cmd.SetArgs([]string{"app", "--type", "branch.ready", "--branch", "main"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.Contains, `"id": "evt_1"`)
}

func TestDatabase_EventListCmd_RequiresType(t *testing.T) {
	c := qt.New(t)

	format := printer.JSON
	p := printer.NewPrinter(&format)
	cmd := EventListCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Events: &mock.EventsService{}}, nil
		},
	})
	cmd.SetArgs([]string{"app"})
	err := cmd.Execute()
	c.Assert(err, qt.ErrorMatches, `--type is required`)
}
