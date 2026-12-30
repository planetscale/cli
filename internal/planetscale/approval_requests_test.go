package planetscale

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
)

func TestApprovalRequests_ListOrganization(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/approval-requests")
		c.Assert(r.URL.Query().Get("page"), qt.Equals, "2")
		c.Assert(r.URL.Query().Get("per_page"), qt.Equals, "10")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"data": [{
				"id": "apr_1",
				"action": "delete_database",
				"expires_at": "2021-01-14T10:19:23.000Z",
				"approved_at": null,
				"created_at": "2021-01-14T10:19:23.000Z",
				"updated_at": "2021-01-14T10:19:23.000Z",
				"target": {"id": "db_1", "name": "app", "created_at": "2021-01-14T10:19:23.000Z", "updated_at": "2021-01-14T10:19:23.000Z", "deleted_at": null},
				"actor": {"id": "user_1", "display_name": "Ada", "avatar_url": "https://example.com/a.png"},
				"approved_by": null
			}]
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.ApprovalRequests.ListOrganization(context.Background(), &ListOrganizationApprovalRequestsRequest{
		Organization: testOrg,
	}, WithPage(2), WithPerPage(10))
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.HasLen, 1)
	c.Assert(got[0].ID, qt.Equals, "apr_1")
	c.Assert(got[0].Action, qt.Equals, "delete_database")
	c.Assert(got[0].Target.Name, qt.Equals, "app")
	c.Assert(got[0].Actor.Name, qt.Equals, "Ada")
	c.Assert(got[0].ApprovedBy, qt.IsNil)
	c.Assert(got[0].CreatedAt, qt.Equals, time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC))
}

func TestApprovalRequests_CancelOrganization(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/approval-requests/apr_1")
		w.WriteHeader(http.StatusNoContent)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	err = client.ApprovalRequests.CancelOrganization(context.Background(), &CancelOrganizationApprovalRequestRequest{
		Organization: testOrg,
		ID:           "apr_1",
	})
	c.Assert(err, qt.IsNil)
}

func TestApprovalRequests_ListDatabase(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/app/approval-requests")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"data":[{"id":"apr_2","action":"disable_multi_admin_deletion","expires_at":"2021-01-14T10:19:23.000Z","approved_at":null,"created_at":"2021-01-14T10:19:23.000Z","updated_at":"2021-01-14T10:19:23.000Z","target":{"id":"org_1","name":"my-org","created_at":"2021-01-14T10:19:23.000Z","updated_at":"2021-01-14T10:19:23.000Z","deleted_at":null},"actor":{"id":"user_1","display_name":"Ada","avatar_url":""},"approved_by":null}]}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.ApprovalRequests.ListDatabase(context.Background(), &ListDatabaseApprovalRequestsRequest{
		Organization: testOrg,
		Database:     "app",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.HasLen, 1)
	c.Assert(got[0].ID, qt.Equals, "apr_2")
}

func TestApprovalRequests_CancelDatabase(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/app/approval-requests/apr_2")
		w.WriteHeader(http.StatusNoContent)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	c.Assert(client.ApprovalRequests.CancelDatabase(context.Background(), &CancelDatabaseApprovalRequestRequest{
		Organization: testOrg,
		Database:     "app",
		ID:           "apr_2",
	}), qt.IsNil)
}

func TestApprovalRequests_ListKeyspace(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/app/branches/main/keyspaces/sharded/approval-requests")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"data":[{"id":"apr_3","action":"delete_keyspace","expires_at":"2021-01-14T10:19:23.000Z","approved_at":null,"created_at":"2021-01-14T10:19:23.000Z","updated_at":"2021-01-14T10:19:23.000Z","target":{"id":"ks_1","name":"sharded","created_at":"2021-01-14T10:19:23.000Z","updated_at":"2021-01-14T10:19:23.000Z","deleted_at":null},"actor":{"id":"user_1","display_name":"Ada","avatar_url":""},"approved_by":null}]}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.ApprovalRequests.ListKeyspace(context.Background(), &ListKeyspaceApprovalRequestsRequest{
		Organization: testOrg,
		Database:     "app",
		Branch:       "main",
		Keyspace:     "sharded",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.HasLen, 1)
	c.Assert(got[0].Action, qt.Equals, "delete_keyspace")
}

func TestApprovalRequests_CancelKeyspace(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/app/branches/main/keyspaces/sharded/approval-requests/apr_3")
		w.WriteHeader(http.StatusNoContent)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	c.Assert(client.ApprovalRequests.CancelKeyspace(context.Background(), &CancelKeyspaceApprovalRequestRequest{
		Organization: testOrg,
		Database:     "app",
		Branch:       "main",
		Keyspace:     "sharded",
		ID:           "apr_3",
	}), qt.IsNil)
}
