package planetscale

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestAuthAttempts_List(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/auth-attempts")
		c.Assert(r.Header.Get("Accept"), qt.Equals, ndjsonMediaType)
		c.Assert(r.URL.Query().Get("start_at"), qt.Equals, "2026-07-22T11:00:00Z")
		c.Assert(r.URL.Query().Get("limit"), qt.Equals, "2")
		w.Header().Set("Content-Type", ndjsonMediaType)
		w.WriteHeader(200)
		_, err := io.WriteString(w, `{"id":"aaa","occurred_at":"2026-07-22 11:10:00.000","source_ip":"203.0.113.10","source_port":54321,"organization_id":"org1","organization_name":"my-org","database_id":"db1","database_name":"app","branch_id":"br1","branch_name":"main","username":"app","startup_database":"postgres","outcome":"allow","failure_reason":"","sqlstate":"","backend_route":"postgres","auth_protocol":"scram"}
{"id":"bbb","occurred_at":"2026-07-22 11:11:00.000","source_ip":"203.0.113.11","source_port":1234,"organization_id":"org1","organization_name":"my-org","database_id":"db1","database_name":"app","branch_id":"br1","branch_name":"main","username":"late","startup_database":"postgres","outcome":"deny","failure_reason":"bad_password","sqlstate":"28P01","backend_route":"pgbouncer","auth_protocol":"scram"}
{"next_cursor":"cursor-2","has_more":true}
`)
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	page, err := client.AuthAttempts.List(context.Background(), &ListAuthAttemptsRequest{
		Organization: testOrg,
		StartAt:      "2026-07-22T11:00:00Z",
		Limit:        2,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(page.Attempts, qt.HasLen, 2)
	c.Assert(page.Attempts[0].ID, qt.Equals, "aaa")
	c.Assert(page.Attempts[0].Username, qt.Equals, "app")
	c.Assert(page.Attempts[1].Outcome, qt.Equals, "deny")
	c.Assert(page.NextCursor, qt.Equals, "cursor-2")
	c.Assert(page.HasMore, qt.IsTrue)
}

func TestAuthAttempts_List_Cursor(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.URL.Query().Get("cursor"), qt.Equals, "cursor-2")
		c.Assert(r.URL.Query().Get("start_at"), qt.Equals, "")
		w.WriteHeader(200)
		_, err := io.WriteString(w, `{"next_cursor":"cursor-3","has_more":false}
`)
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	page, err := client.AuthAttempts.List(context.Background(), &ListAuthAttemptsRequest{
		Organization: testOrg,
		Cursor:       "cursor-2",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(page.Attempts, qt.HasLen, 0)
	c.Assert(page.NextCursor, qt.Equals, "cursor-3")
	c.Assert(page.HasMore, qt.IsFalse)
}

func TestAuthAttempts_List_RejectsCursorAndStartAt(t *testing.T) {
	c := qt.New(t)

	client, err := NewClient(WithBaseURL("http://example.invalid"))
	c.Assert(err, qt.IsNil)

	_, err = client.AuthAttempts.List(context.Background(), &ListAuthAttemptsRequest{
		Organization: testOrg,
		Cursor:       "cursor-2",
		StartAt:      "2026-07-22T11:00:00Z",
	})
	c.Assert(err, qt.ErrorMatches, `pass either cursor or start_at, not both`)
}

func TestAuthAttempts_List_MissingTrailer(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, err := io.WriteString(w, `{"id":"aaa","occurred_at":"2026-07-22 11:10:00.000","source_ip":"203.0.113.10","source_port":1,"organization_id":"org1","organization_name":"my-org","database_id":"db1","database_name":"app","branch_id":"br1","branch_name":"main","username":"app","startup_database":"postgres","outcome":"allow","failure_reason":"","sqlstate":"","backend_route":"postgres","auth_protocol":"scram"}
`)
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	_, err = client.AuthAttempts.List(context.Background(), &ListAuthAttemptsRequest{Organization: testOrg})
	c.Assert(err, qt.ErrorMatches, `auth attempt stream ended without a pagination line; retry with the same cursor`)
}
