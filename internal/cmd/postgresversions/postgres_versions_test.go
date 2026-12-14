package postgresversions_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmd/branch"
	"github.com/planetscale/cli/internal/cmd/org"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func TestPostgresVersionsCommands(t *testing.T) {
	const neki = `{"type":"PostgresVersion","id":"18.6","engine":"neki","version":"18.6","major_version":"18","minor_version":"6","default":false,"default_for_major_version":true,"preview":true}`
	const postgres = `{"id":"18.7","engine":"postgresql","version":"18.7","major_version":"18","minor_version":"7","default":true,"default_for_major_version":true,"preview":false}`
	for _, test := range []struct {
		name     string
		command  func(*cmdutil.Helper) *cobra.Command
		args     []string
		path     string
		query    url.Values
		response string
	}{
		{
			name:     "organization both engines",
			command:  org.OrgCmd,
			path:     "/v1/organizations/acme/postgres-versions",
			query:    url.Values{},
			response: "[" + neki + "," + postgres + "]",
		},
		{
			name:     "organization one engine",
			command:  org.OrgCmd,
			args:     []string{"--engine", "neki"},
			path:     "/v1/organizations/acme/postgres-versions",
			query:    url.Values{"engine": {"neki"}},
			response: "[" + neki + "]",
		},
		{
			name:     "branch versions",
			command:  branch.BranchCmd,
			args:     []string{"app", "main"},
			path:     "/v1/organizations/acme/databases/app/branches/main/postgres-versions",
			query:    url.Values{},
			response: "[" + neki + "]",
		},
		{
			name:     "branch with no versions",
			command:  branch.BranchCmd,
			args:     []string{"app", "dev"},
			path:     "/v1/organizations/acme/databases/app/branches/dev/postgres-versions",
			query:    url.Values{},
			response: "[]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := qt.New(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c.Check(r.Method, qt.Equals, http.MethodGet)
				c.Check(r.URL.Path, qt.Equals, test.path)
				c.Check(r.URL.Query(), qt.DeepEquals, test.query)
				_, _ = w.Write([]byte(test.response))
			}))
			t.Cleanup(server.Close)
			client, err := ps.NewClient(ps.WithBaseURL(server.URL))
			c.Assert(err, qt.IsNil)

			var out bytes.Buffer
			format := printer.JSON
			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&out)
			cmd := test.command(&cmdutil.Helper{
				Config:  &config.Config{AccessToken: "test-token"},
				Printer: p,
				Client:  func() (*ps.Client, error) { return client, nil },
			})
			cmd.SetArgs(append([]string{"postgres-versions", "--org", "acme"}, test.args...))
			c.Assert(cmd.Execute(), qt.IsNil)
			c.Assert(out.String(), qt.JSONEquals, json.RawMessage(test.response))
		})
	}
}
