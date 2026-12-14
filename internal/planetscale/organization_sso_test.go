package planetscale

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
)

func TestOrganizationSSO_Get(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"id": "org_1",
			"type": "OrganizationSSO",
			"enabled": true,
			"configured": false,
			"directory": false,
			"has_verified_domain": true,
			"domain_verification_url": null,
			"domains": [{
				"id": "dom_1",
				"type": "OrganizationDomain",
				"domain": "example.com",
				"state": "verified",
				"verified_at": "2021-01-14T10:19:23.000Z",
				"failure_reason": null,
				"created_at": "2021-01-14T10:19:23.000Z",
				"updated_at": "2021-01-14T10:19:23.000Z"
			}]
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	sso, err := client.OrganizationSSO.Get(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(sso.Enabled, qt.IsTrue)
	c.Assert(sso.Configured, qt.IsFalse)
	c.Assert(sso.HasVerifiedDomain, qt.IsTrue)
	c.Assert(sso.DomainVerificationURL, qt.IsNil)
	c.Assert(sso.Domains, qt.HasLen, 1)
	c.Assert(sso.Domains[0].Domain, qt.Equals, "example.com")
	c.Assert(sso.Domains[0].VerifiedAt, qt.Not(qt.IsNil))
	c.Assert(*sso.Domains[0].VerifiedAt, qt.Equals, time.Date(2021, time.January, 14, 10, 19, 23, 0, time.UTC))
}

func TestOrganizationSSO_Enable(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"id": "org_1",
			"type": "OrganizationSSO",
			"enabled": true,
			"configured": false,
			"directory": false,
			"has_verified_domain": false,
			"domain_verification_url": "https://portal.example/verify",
			"domains": []
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	sso, err := client.OrganizationSSO.Enable(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(sso.Enabled, qt.IsTrue)
	c.Assert(sso.DomainVerificationURL, qt.Not(qt.IsNil))
	c.Assert(*sso.DomainVerificationURL, qt.Equals, "https://portal.example/verify")
}

func TestOrganizationSSO_Configure(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/configure")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"portal_url":"https://portal.example/sso"}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	portal, err := client.OrganizationSSO.Configure(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(portal.PortalURL, qt.Equals, "https://portal.example/sso")
}

func TestOrganizationSSO_ListDomains(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/domains")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`[{
			"id": "dom_1",
			"type": "OrganizationDomain",
			"domain": "example.com",
			"state": "pending",
			"verified_at": null,
			"failure_reason": null,
			"created_at": "2021-01-14T10:19:23.000Z",
			"updated_at": "2021-01-14T10:19:23.000Z"
		}]`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	domains, err := client.OrganizationSSO.ListDomains(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(domains, qt.HasLen, 1)
	c.Assert(domains[0].ID, qt.Equals, "dom_1")
	c.Assert(domains[0].State, qt.Equals, "pending")
}

func TestOrganizationSSO_Disable(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"id":"org_1","type":"OrganizationSSO","enabled":false,"configured":false,"directory":false,"has_verified_domain":false,"domains":[],"domain_verification_url":null}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	sso, err := client.OrganizationSSO.Disable(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(sso.Enabled, qt.IsFalse)
}

func TestOrganizationSSO_EnableDirectory(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/directory")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"portal_url":"https://portal.example/dsync"}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	portal, err := client.OrganizationSSO.EnableDirectory(context.Background(), &OrganizationSSORequest{Organization: "my-org"})
	c.Assert(err, qt.IsNil)
	c.Assert(portal.PortalURL, qt.Equals, "https://portal.example/dsync")
}

func TestOrganizationSSO_DeleteDomain(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/domains/dom_1")
		w.WriteHeader(204)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	err = client.OrganizationSSO.DeleteDomain(context.Background(), &OrganizationSSODomainRequest{
		Organization: "my-org",
		DomainID:     "dom_1",
	})
	c.Assert(err, qt.IsNil)
}

func TestOrganizationSSO_GetDomain(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/domains/dom_1")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"id": "dom_1",
			"type": "OrganizationDomain",
			"domain": "example.com",
			"state": "pending",
			"verified_at": null,
			"failure_reason": null,
			"created_at": "2021-01-14T10:19:23.000Z",
			"updated_at": "2021-01-14T10:19:23.000Z"
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	domain, err := client.OrganizationSSO.GetDomain(context.Background(), &OrganizationSSODomainRequest{
		Organization: "my-org",
		DomainID:     "dom_1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(domain.ID, qt.Equals, "dom_1")
	c.Assert(domain.Domain, qt.Equals, "example.com")
	c.Assert(domain.State, qt.Equals, "pending")
}

func TestOrganizationSSO_ListChanges(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/sso/changes")
		c.Assert(r.URL.Query().Get("user_id"), qt.Equals, "user_1")
		c.Assert(r.URL.Query().Get("kind"), qt.Equals, "role")
		c.Assert(r.URL.Query().Get("exclude_no_changes"), qt.Equals, "true")
		c.Assert(r.URL.Query().Get("starting_after"), qt.Equals, "chg_0")
		c.Assert(r.URL.Query().Get("limit"), qt.Equals, "10")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"type": "list",
			"has_next": false,
			"has_prev": false,
			"cursor_start": "chg_1",
			"cursor_end": "chg_1",
			"data": [{
				"type": "SsoChange",
				"id": "chg_1",
				"kind": "role",
				"source": "sso_login",
				"identity_provider": "Okta",
				"outcome": "changed",
				"previous_role": "member",
				"previous_role_name": "Member",
				"resulting_role": "admin",
				"resulting_role_name": "Admin",
				"role_attribute_key": "role.slug",
				"role_attribute_value": "admin",
				"role_attribute_missing": false,
				"idp_groups": ["admins"],
				"team": null,
				"user": {"id": "user_1", "display_name": "Ada", "email": "ada@example.com", "avatar_url": ""},
				"actor_display_name": "Okta",
				"no_changes": false,
				"reason": "SSO assigned admin",
				"reason_detail": null,
				"created_at": "2021-01-14T10:19:23.000Z"
			}]
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.OrganizationSSO.ListChanges(context.Background(), &ListOrganizationSSOChangesRequest{
		Organization:     "my-org",
		UserID:           "user_1",
		Kind:             "role",
		ExcludeNoChanges: true,
	}, WithStartingAfter("chg_0"), WithLimit(10))
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.HasLen, 1)
	c.Assert(got[0].ID, qt.Equals, "chg_1")
	c.Assert(got[0].Kind, qt.Equals, "role")
	c.Assert(got[0].User.Email, qt.Equals, "ada@example.com")
	c.Assert(got[0].PreviousRole, qt.IsNotNil)
	c.Assert(*got[0].PreviousRole, qt.Equals, "member")
}
