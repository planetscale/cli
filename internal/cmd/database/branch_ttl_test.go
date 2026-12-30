package database

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

const ttlPreviewJSON = `{"ttl":604800,"minimum_expires_at":"2027-01-06T19:00:00.000Z","branches":[
{"id":"b1","name":"feature-x","created_at":"2026-11-01T10:00:00.000Z","last_activity_at":null,"expires_at":"2027-01-06T19:00:00.000Z","has_open_deploy_request":false},
{"id":"b2","name":"feature-y","created_at":"2026-12-20T10:00:00.000Z","last_activity_at":"2026-12-28T08:30:00.000Z","expires_at":"2027-01-27T08:30:00.000Z","has_open_deploy_request":true}]}`

type ttlAPI struct {
	saved    string
	preview  string
	conflict bool
	calls    []string
}

func (a *ttlAPI) run(t *testing.T, format printer.Format, args ...string) (string, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		route := strings.Join(strings.Fields(r.Method+" "+strings.TrimPrefix(r.URL.RequestURI(), "/v1/organizations/org/databases/db")+" "+string(body)), " ")
		a.calls = append(a.calls, route)
		switch {
		case r.Method == http.MethodPost && a.conflict:
			w.WriteHeader(http.StatusConflict)
			io.WriteString(w, `{"code":"conflict","message":"Some branches are no longer eligible. Preview again before applying."}`)
		case strings.Contains(r.URL.Path, "/branch-ttl"):
			io.WriteString(w, a.preview)
		default:
			fmt.Fprintf(w, `{"name":"db","kind":"postgresql","branch_ttl_enabled":true,"default_branch_ttl":%s}`, a.saved)
		}
	}))
	defer server.Close()

	var buf bytes.Buffer
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)
	if format == printer.Human {
		p.SetHumanOutput(&buf)
	}
	cmd := UpdateCmd(&cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "org"},
		Client:  func() (*ps.Client, error) { return ps.NewClient(ps.WithBaseURL(server.URL)) },
	})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(append([]string{"db"}, args...))
	err := cmd.Execute()
	return buf.String(), err
}

func TestDatabase_UpdateDefaultBranchTTL(t *testing.T) {
	c := qt.New(t)
	api := &ttlAPI{saved: "604800"}
	out, err := api.run(t, printer.Human, "--default-branch-ttl", "7d")
	c.Assert(err, qt.IsNil)
	c.Assert(out, qt.Matches, `(?s).*Default Branch TTL\s+7 days\n.*`)
	_, err = api.run(t, printer.JSON, "--default-branch-ttl", "never")
	c.Assert(err, qt.IsNil)
	c.Assert(api.calls, qt.DeepEquals, []string{`PATCH {"default_branch_ttl":604800}`, `PATCH {"default_branch_ttl":null}`})
}

func TestDatabase_ApplyBranchTTL(t *testing.T) {
	const (
		preview = "GET /branch-ttl-preview?ttl=604800"
		save    = `PATCH {"default_branch_ttl":604800}`
		apply   = `POST /branch-ttl {"ttl":604800,"branch_ids":["b1","b2"]}`
	)
	args := []string{"--default-branch-ttl", "7d", "--apply-to-existing-branches"}
	var shown ps.BranchTTLPreview
	qt.Assert(t, json.Unmarshal([]byte(ttlPreviewJSON), &shown), qt.IsNil)
	id := branchTTLConfirmationID(&shown)
	confirmed := append(args[:3:3], "--confirm", id)

	t.Run("previews and changes nothing without confirmation", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null", preview: ttlPreviewJSON}
		out, err := api.run(t, printer.Human, args...)
		c.Assert(err, qt.ErrorMatches, `.*--confirm `+id+`.*`)
		c.Assert(out, qt.Matches, `(?s).*feature-x.*none.*2027-01-06T19:00:00Z.*feature-y.*2027-01-27T08:30:00Z.*`)
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview})

		out, err = api.run(t, printer.JSON, args...)
		c.Assert(err, qt.IsNotNil)
		var resp branchTTLError
		c.Assert(json.Unmarshal([]byte(out), &resp), qt.IsNil)
		c.Assert(resp.Code(), qt.Equals, "CONFIRMATION_REQUIRED")
		c.Assert(resp.Preview.Branches, qt.HasLen, 2)
		c.Assert(resp.ConfirmationID, qt.Equals, id)
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview, "GET", preview})
	})

	t.Run("refuses a confirmation for a different set of branches", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null", preview: strings.Replace(ttlPreviewJSON, `"b2"`, `"b3"`, 1)}
		out, err := api.run(t, printer.JSON, confirmed...)
		c.Assert(err, qt.IsNotNil)
		var resp branchTTLError
		c.Assert(json.Unmarshal([]byte(out), &resp), qt.IsNil)
		c.Assert(resp.Code(), qt.Equals, "CONFIRMATION_REQUIRED")
		c.Assert(resp.ConfirmationID, qt.Not(qt.Equals), id)
		c.Assert(resp.Preview.Branches[1].ID, qt.Equals, "b3")

		api.preview = `{"ttl":604800,"branches":[]}`
		_, err = api.run(t, printer.Human, confirmed...)
		c.Assert(err, qt.ErrorMatches, `.*does not match.*`)
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview, "GET", preview})
	})

	t.Run("saves the default then applies to the previewed branches", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null", preview: ttlPreviewJSON}
		out, err := api.run(t, printer.JSON, confirmed...)
		c.Assert(err, qt.IsNil)
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview, save, apply})
		c.Assert(out, qt.Contains, `"feature-y"`)
	})

	t.Run("applies the saved default without rewriting it", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "604800", preview: ttlPreviewJSON}
		out, err := api.run(t, printer.CSV, "--apply-to-existing-branches", "--confirm", id)
		c.Assert(err, qt.IsNil)
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", "GET /branch-ttl-preview", apply})
		c.Assert(out, qt.Contains, "feature-x,2026-11-01T10:00:00Z,none,2027-01-06T19:00:00Z,false")
	})

	t.Run("only saves the default when no branch is eligible", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null", preview: `{"ttl":604800,"branches":[]}`}
		out, err := api.run(t, printer.Human, args...)
		c.Assert(err, qt.IsNil)
		c.Assert(out, qt.Contains, "No existing branches")
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview, save})
	})

	t.Run("reloads the preview on conflict", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null", preview: ttlPreviewJSON, conflict: true}
		out, err := api.run(t, printer.Human, confirmed...)
		c.Assert(err, qt.ErrorMatches, `the default branch TTL was saved.*no longer eligible.*`)
		c.Assert(out, qt.Contains, "Updated preview:")
		c.Assert(api.calls, qt.DeepEquals, []string{"GET", preview, save, apply, preview})

		out, err = api.run(t, printer.JSON, confirmed...)
		c.Assert(err, qt.IsNotNil)
		var resp branchTTLError
		c.Assert(json.Unmarshal([]byte(out), &resp), qt.IsNil)
		c.Assert(resp.Code(), qt.Equals, "conflict")
		c.Assert(resp.Preview, qt.IsNotNil)
	})

	t.Run("rejects invalid combinations", func(t *testing.T) {
		c := qt.New(t)
		api := &ttlAPI{saved: "null"}
		for _, bad := range [][]string{
			{"--apply-to-existing-branches", "--default-branch-ttl", "never"},
			{"--apply-to-existing-branches", "--new-name", "other"},
			{"--default-branch-ttl", "7d", "--confirm", id},
			{"--apply-to-existing-branches", "--confirm", ""},
		} {
			_, err := api.run(t, printer.Human, bad...)
			c.Assert(err, qt.IsNotNil)
		}
		c.Assert(api.calls, qt.HasLen, 0)
	})
}
