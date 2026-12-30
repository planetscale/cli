package database

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"

	"github.com/AlecAivazis/survey/v2"
	qt "github.com/frankban/quicktest"
)

func TestDatabase_DeleteCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := map[string]string{
		"result":   "database deleted",
		"database": db,
	}

	svc := &mock.DatabaseService{
		DeleteFn: func(ctx context.Context, req *ps.DeleteDatabaseRequest) (*ps.DatabaseDeletionRequest, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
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
				Databases: svc,
			}, nil
		},
	}

	cmd := DeleteCmd(ch)
	cmd.SetArgs([]string{db, "--force"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.DeleteFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_DeleteCmdWithDeletionRequest(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	svc := &mock.DatabaseService{
		DeleteFn: func(ctx context.Context, req *ps.DeleteDatabaseRequest) (*ps.DatabaseDeletionRequest, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Database, qt.Equals, db)
			return &ps.DatabaseDeletionRequest{
				ID: "test-planetscale-id",
			}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
			}, nil
		},
	}

	cmd := DeleteCmd(ch)
	cmd.SetArgs([]string{db, "--force"})
	err := cmd.Execute()

	c.Assert(svc.DeleteFnInvoked, qt.IsTrue)
	c.Assert(err.Error(), qt.Equals, "A deletion request for database planetscale was successfully created. Database will be deleted after another database administrator also requests deletion.")
}

func TestDatabase_DeleteCmdPreview(t *testing.T) {
	setTestTTY(t, true)
	askDeleteConfirmation = func(_ survey.Prompt, response any, _ ...survey.AskOpt) error {
		*response.(*string) = "orders"
		return nil
	}
	t.Cleanup(func() { askDeleteConfirmation = survey.AskOne })

	lastActivity := time.Now().Add(-12 * time.Minute).UTC().Format(time.RFC3339)
	tests := []struct {
		name       string
		status     int
		body       string
		multiAdmin bool
		want       string
	}{
		{
			name: "in use", status: 200,
			body: `{"in_use":true,"window_hours":24,"query_count":18234,"egress_bytes":52428800,"last_activity_at":"` + lastActivity + `","restore_window_hours":120}`,
			want: "This database is in use. In the last 24 hours it ran 18,234 queries and sent 50 MiB of data. Last activity was 12 minutes ago. Deleting it will break any application still using it.\n" +
				"This database will go offline immediately. An organization admin can restore only its default branch from the latest backup for 5 days.\n",
		},
		{
			name: "egress only", status: 200,
			body: `{"in_use":true,"window_hours":24,"query_count":null,"egress_bytes":52428800,"last_activity_at":null,"restore_window_hours":null}`,
			want: "This database is in use. In the last 24 hours it sent 50 MiB of data. Deleting it will break any application still using it.\n",
		},
		{
			name: "idle", status: 200,
			body: `{"in_use":false,"window_hours":24,"query_count":0,"egress_bytes":0,"last_activity_at":null,"restore_window_hours":36}`,
			want: "No significant traffic in the last 24 hours.\n" +
				"This database will go offline immediately. An organization admin can restore only its default branch from the latest backup for 36 hours.\n",
		},
		{
			name: "multi-admin", status: 200, multiAdmin: true,
			body: `{"in_use":false,"window_hours":24,"restore_window_hours":120}`,
			want: "No significant traffic in the last 24 hours.\n" +
				"This database will go offline as soon as it is deleted. An organization admin can restore only its default branch from the latest backup for 5 days.\n",
		},
		{name: "unavailable", status: 404, body: `{"code":"not_found","message":"Not Found"}`},
		{name: "empty", status: 200, body: `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			previewed, deleted := false, false
			out, err := runAgainstAPI(t, DeleteCmd, printer.Human, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v1/organizations/acme/databases/orders":
					fmt.Fprintf(w, `{"name":"orders","multiple_admins_required_for_deletion":%t}`, tt.multiAdmin)
				case "GET /v1/organizations/acme/databases/orders/deletion-preview":
					previewed = true
					w.WriteHeader(tt.status)
					fmt.Fprint(w, tt.body)
				case "DELETE /v1/organizations/acme/databases/orders":
					deleted = true
					w.WriteHeader(http.StatusNoContent)
				}
			}, "orders")
			c.Assert(err, qt.IsNil)
			c.Assert(previewed && deleted, qt.IsTrue)
			before, after, _ := strings.Cut(out, "\r")
			c.Assert(before, qt.Equals, tt.want)
			c.Assert(after, qt.Contains, "Database orders was successfully deleted.")
		})
	}
}
