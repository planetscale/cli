package branch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func TestBranchTTL(t *testing.T) {
	const (
		active = `{"name":"dev","ttl":604800,"expires_at":"2027-01-06T19:00:00.000Z","expiry_paused_reason":null}`
		paused = `{"name":"dev","ttl":604800,"expires_at":"2027-01-06T19:00:00.000Z","expiry_paused_reason":"open_deploy_request"}`
		other  = `{"name":"dev","ttl":5400,"expiry_paused_reason":"something_new"}`
		none   = `{"name":"dev","ttl":null,"expires_at":null,"expiry_paused_reason":null}`
	)
	tests := []struct {
		name     string
		cmd      func(*cmdutil.Helper) *cobra.Command
		args     []string
		response string
		wantTTL  string // raw JSON sent; empty means omitted
		wantOut  string
	}{
		{"create inherits", CreateCmd, nil, active, "", "Auto-deletes after 7 days idle\n"},
		{"create sets", CreateCmd, []string{"--ttl", "7d"}, active, "604800", "Auto-deletes after 7 days idle\n"},
		{"create opts out", CreateCmd, []string{"--ttl", "never"}, none, "null", ""},
		{"update sets", UpdateCmd, []string{"--ttl", "604800"}, active, "604800", "Auto-deletes after 7 days idle\n"},
		{"update clears", UpdateCmd, []string{"--ttl", "never"}, none, "null", "Auto-delete is off\n"},
		{"update leaves alone", UpdateCmd, []string{"--new-name", "dev"}, active, "", "Auto-deletes after 7 days idle\n"},
		{"show paused", ShowCmd, nil, paused, "", "Auto-delete paused: An open deploy request is delaying deletion. The branch will be deleted after 30 days without activity.\n"},
		{"show unknown pause", ShowCmd, nil, other, "", "Auto-delete paused\n"},
	}

	for _, kind := range []string{"mysql", "postgresql"} {
		for _, tt := range tests {
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				c := qt.New(t)
				var sent string
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/v1/organizations/org/databases/db" {
						fmt.Fprintf(w, `{"name":"db","kind":%q}`, kind)
						return
					}
					if r.Method != http.MethodGet {
						var body map[string]json.RawMessage
						c.Check(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
						sent = string(body["ttl"])
					}
					io.WriteString(w, tt.response)
				}))
				defer server.Close()

				run := func(format printer.Format) string {
					var buf bytes.Buffer
					p := printer.NewPrinter(&format)
					p.SetHumanOutput(&buf)
					p.SetResourceOutput(&buf)
					cmd := tt.cmd(&cmdutil.Helper{
						Printer: p,
						Config:  &config.Config{Organization: "org"},
						Client:  func() (*ps.Client, error) { return ps.NewClient(ps.WithBaseURL(server.URL)) },
					})
					cmd.SetArgs(append([]string{"db", "dev"}, tt.args...))
					c.Assert(cmd.Execute(), qt.IsNil)
					return buf.String()
				}

				out := run(printer.Human)
				c.Assert(sent, qt.Equals, tt.wantTTL)
				if tt.wantOut == "" {
					c.Assert(out, qt.Not(qt.Contains), "Auto-delete")
				} else {
					c.Assert(out, qt.Contains, tt.wantOut)
				}
				if tt.response == paused {
					c.Assert(run(printer.JSON), qt.Contains, `"expiry_paused_reason": "open_deploy_request"`)
				}
			})
		}
	}
}

func TestBranchTTLRejectsOutOfRange(t *testing.T) {
	for _, v := range []string{"", "0", "59m", "91d"} {
		cmd := CreateCmd(&cmdutil.Helper{Config: &config.Config{Organization: "org"}})
		cmd.SetArgs([]string{"db", "dev", "--ttl", v})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		qt.Assert(t, cmd.Execute(), qt.ErrorMatches, `--ttl must be a duration between 1h and 90d.*`)
	}
}
