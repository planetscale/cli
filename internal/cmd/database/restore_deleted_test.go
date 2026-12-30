package database

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func runAgainstAPI(t *testing.T, newCmd func(*cmdutil.Helper) *cobra.Command, format printer.Format, handler http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	var buf bytes.Buffer
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)
	if format == printer.Human {
		p.SetHumanOutput(&buf)
	}
	cmd := newCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "acme"},
		Client:  func() (*ps.Client, error) { return ps.NewClient(ps.WithBaseURL(server.URL)) },
	})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func setTestTTY(t *testing.T, tty bool) {
	previous := printer.IsTTY
	printer.IsTTY = tty
	t.Cleanup(func() { printer.IsTTY = previous })
}

func deletedJSON(id, name, kind, extra string) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"kind":%q,"region":"us-east","default_branch":"main","cluster_size":"PS-10",`+
		`"deleted_at":"2026-12-30T18:00:00Z","deleted_by":null,"backup_completed_at":"2026-12-30T12:00:00Z",`+
		`"restorable_until":"2027-01-04T18:00:00Z",%s}`, id, name, kind, extra)
}

const (
	restorableJSON = `"restorable":true,"unavailable_reason":null,"name_taken":false`
	expiredJSON    = `"restorable":false,"unavailable_reason":"expired","name_taken":false`
	takenJSON      = `"restorable":true,"unavailable_reason":null,"name_taken":true`
)

// deletedAPI serves one deleted database per page and records restore calls.
type deletedAPI struct {
	pages    []string
	restored string
	conflict bool
}

func (a *deletedAPI) handle(w http.ResponseWriter, r *http.Request) {
	const base = "/v1/organizations/acme/deleted-databases"
	switch {
	case r.Method == http.MethodGet && r.URL.Path == base:
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		next := "null"
		if page < len(a.pages) {
			next = strconv.Itoa(page + 1)
		}
		fmt.Fprintf(w, `{"data":[%s],"next_page":%s}`, a.pages[page-1], next)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, base+"/") && strings.HasSuffix(r.URL.Path, "/restore"):
		body, _ := io.ReadAll(r.Body)
		a.restored = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, base+"/"), "/restore") + " " + strings.TrimSpace(string(body))
		if a.conflict {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"code":"name_taken","message":"Name has already been taken"}`)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"name":"restored","default_branch":"main"}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestDatabase_ListCmdDeleted(t *testing.T) {
	c := qt.New(t)
	entry := deletedJSON("db1", "orders", "postgresql", restorableJSON)

	out, err := runAgainstAPI(t, ListCmd, printer.JSON, func(w http.ResponseWriter, r *http.Request) {
		c.Check(r.URL.Path, qt.Equals, "/v1/organizations/acme/deleted-databases")
		c.Check(r.URL.RawQuery, qt.Equals, "page=2&per_page=10")
		fmt.Fprintf(w, `{"data":[%s],"next_page":null}`, entry)
	}, "--deleted", "--page", "2", "--per-page", "10")
	c.Assert(err, qt.IsNil)
	c.Assert(out, qt.JSONEquals, json.RawMessage("["+entry+"]"))

	_, err = runAgainstAPI(t, ListCmd, printer.JSON, http.NotFound, "--deleted")
	c.Assert(err, qt.ErrorMatches, "restoring deleted databases is not available for organization acme")
}

func TestDatabase_RestoreDeletedCmd(t *testing.T) {
	pages := []string{
		deletedJSON("db1", "orders", "postgresql", expiredJSON),
		deletedJSON("db2", "orders", "postgresql", restorableJSON),
		deletedJSON("db3", "db4", "postgresql", restorableJSON),
		deletedJSON("db4", "users", "mysql", restorableJSON),
		deletedJSON("db5", "users", "mysql", restorableJSON),
		deletedJSON("db6", "taken", "postgresql", takenJSON),
		deletedJSON("db7", "legacy", "mysql", takenJSON),
	}

	tests := []struct {
		name     string
		args     []string
		conflict bool
		restored string
		err      string
	}{
		{name: "only restorable match on a later page", args: []string{"orders", "--force"}, restored: "db2 {}"},
		{name: "id wins over name", args: []string{"db4", "--force"}, restored: "db4 {}"},
		{name: "ambiguous name", args: []string{"users", "--force"}, err: "multiple restorable databases are named users, use an ID instead: db4, db5"},
		{name: "not restorable", args: []string{"db1", "--force"}, err: "database orders cannot be restored: restore window ended"},
		{name: "unknown", args: []string{"nope", "--force"}, err: "deleted database nope does not exist in organization acme"},
		{name: "confirmation required", args: []string{"orders"}, err: `cannot restore database with the output format "json" \(run with --force to override\)`},
		{name: "postgres name taken", args: []string{"taken", "--force"}, err: "a database named taken already exists. Choose a new name with --name"},
		{name: "vitess name taken", args: []string{"legacy", "--force"}, err: "a database named legacy already exists. Vitess databases must keep their original name.*"},
		{name: "vitess rename", args: []string{"db4", "--name", "fresh", "--force"}, err: "--name is only supported for Postgres databases"},
		{name: "rename", args: []string{"taken", "--name", "fresh", "--force"}, restored: `db6 {"name":"fresh"}`},
		{name: "new name taken", args: []string{"taken", "--name", "fresh", "--force"}, conflict: true, restored: `db6 {"name":"fresh"}`, err: "a database named fresh already exists. Choose a new name with --name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			api := &deletedAPI{pages: pages, conflict: tt.conflict}
			out, err := runAgainstAPI(t, RestoreDeletedCmd, printer.JSON, api.handle, tt.args...)
			c.Assert(api.restored, qt.Equals, tt.restored)
			if tt.err != "" {
				c.Assert(err, qt.ErrorMatches, tt.err)
				return
			}
			c.Assert(err, qt.IsNil)
			c.Assert(out, qt.JSONEquals, &ps.Database{Name: "restored", DefaultBranch: "main"})
		})
	}
}

func TestDatabase_RestoreDeletedCmdHuman(t *testing.T) {
	setTestTTY(t, false)
	tests := []struct{ kind, summary, excluded, success string }{
		{"postgresql", "Your existing credentials and connection strings will keep working.", "Other branches, backups, custom configuration, IP restrictions, dedicated PgBouncers", "Your existing credentials will work once it's ready."},
		{"mysql", "You'll need to create new credentials and update your connection strings.", "Other branches, credentials, backups", "Create new credentials once it's ready."},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			c := qt.New(t)
			api := &deletedAPI{pages: []string{deletedJSON("db1", "orders", tt.kind, restorableJSON)}}

			out, err := runAgainstAPI(t, RestoreDeletedCmd, printer.Human, api.handle, "orders")
			c.Assert(err, qt.ErrorMatches, `cannot confirm restore of database "orders".*`)
			c.Assert(out, qt.Contains, "We'll restore the main branch from the backup taken Dec 30, 2026 at 12:00 UTC.")
			c.Assert(out, qt.Contains, "It comes back as a PS-10 cluster in us-east with its original name.")
			c.Assert(out, qt.Contains, tt.summary)
			c.Assert(out, qt.Contains, tt.excluded)
			c.Assert(out, qt.Contains, "Billing resumes now")
			c.Assert(api.restored, qt.Equals, "")

			out, err = runAgainstAPI(t, RestoreDeletedCmd, printer.Human, api.handle, "orders", "--force")
			c.Assert(err, qt.IsNil)
			c.Assert(out, qt.Contains, "Database restored is being restored. "+tt.success+"\n"+
				"Check its progress with: pscale branch show restored main --org acme\n")
		})
	}
}
