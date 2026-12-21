package planetscale

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
)

func TestOIDCTrusts_ListProviders(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.String(), qt.Equals, "/v1/organizations/my-org/oidc-trust-providers")

		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"data": [{
			"name": "github",
			"display_name": "GitHub Actions",
			"issuer": "https://token.actions.githubusercontent.com",
			"required_claims": ["repository", "ref"]
		}]}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	providers, err := client.OIDCTrusts.ListProviders(context.Background(), &ListOIDCTrustProvidersRequest{Organization: testOrg})
	c.Assert(err, qt.IsNil)
	c.Assert(providers, qt.DeepEquals, []*OIDCTrustProvider{{
		Name:           "github",
		DisplayName:    "GitHub Actions",
		Issuer:         "https://token.actions.githubusercontent.com",
		RequiredClaims: []string{"repository", "ref"},
	}})
}

func TestOIDCTrusts_Get(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.String(), qt.Equals, "/v1/organizations/my-org/oidc-trusts/trust-1")

		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"id": "trust-1",
			"display_name": "CI",
			"provider": "aws",
			"issuer_url": "https://123456789012.tokens.sts.global.api.aws",
			"audience": "my-org",
			"max_ttl_seconds": 3600,
			"created_at": "2025-01-15T10:30:00Z",
			"updated_at": "2025-01-16T10:30:00Z",
			"conditions": [{"id": "c1", "claim": "repository", "value": "acme/app"}],
			"accesses": [{"id": "a1", "access": "connect_branch", "resource_name": "mydb", "resource_id": "db1", "resource_type": "Database"}],
			"bulk_database_accesses": ["read_branch"]
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	trust, err := client.OIDCTrusts.Get(context.Background(), &GetOIDCTrustRequest{Organization: testOrg, ID: "trust-1"})
	c.Assert(err, qt.IsNil)
	c.Assert(trust, qt.DeepEquals, &OIDCTrust{
		ID:            "trust-1",
		DisplayName:   "CI",
		Provider:      "aws",
		IssuerURL:     "https://123456789012.tokens.sts.global.api.aws",
		Audience:      "my-org",
		MaxTTLSeconds: 3600,
		CreatedAt:     time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2025, 1, 16, 10, 30, 0, 0, time.UTC),
		Conditions:    []OIDCTrustCondition{{ID: "c1", Claim: "repository", Value: "acme/app"}},
		Accesses: []OIDCTrustAccess{{
			ID: "a1", Access: "connect_branch", ResourceName: "mydb", ResourceID: "db1", ResourceType: "Database",
		}},
		BulkDatabaseAccesses: []string{"read_branch"},
	})
}

func TestOIDCTrusts_Create(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.String(), qt.Equals, "/v1/organizations/my-org/oidc-trusts")
		body, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		c.Assert(string(body), qt.JSONEquals, map[string]any{
			"display_name":    "CI",
			"provider":        "github",
			"max_ttl_seconds": 3600,
			"conditions":      []map[string]string{{"claim": "repository", "value": "acme/app"}},
			"accesses": []map[string]string{
				{"access": "create_databases"},
				{"access": "connect_branch", "database": "mydb"},
			},
			"bulk_database_accesses": []string{"read_branch"},
		})

		w.WriteHeader(201)
		_, err = w.Write([]byte(`{"id": "trust-1"}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	trust, err := client.OIDCTrusts.Create(context.Background(), &CreateOIDCTrustRequest{
		Organization:  testOrg,
		DisplayName:   "CI",
		Provider:      "github",
		MaxTTLSeconds: 3600,
		Conditions:    []OIDCTrustConditionInput{{Claim: "repository", Value: "acme/app"}},
		Accesses: []OIDCTrustAccessInput{
			{Access: "create_databases"},
			{Access: "connect_branch", Database: "mydb"},
		},
		BulkDatabaseAccesses: []string{"read_branch"},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(trust.ID, qt.Equals, "trust-1")

	// Empty lists must encode as [], not null.
	b, err := json.Marshal(&CreateOIDCTrustRequest{Conditions: []OIDCTrustConditionInput{}, Accesses: []OIDCTrustAccessInput{}})
	c.Assert(err, qt.IsNil)
	c.Assert(string(b), qt.Contains, `"conditions":[],"accesses":[]`)
	c.Assert(string(b), qt.Not(qt.Contains), `"issuer_url"`)

	b, err = json.Marshal(&CreateOIDCTrustRequest{
		IssuerURL:  "https://123456789012.tokens.sts.global.api.aws",
		Conditions: []OIDCTrustConditionInput{},
		Accesses:   []OIDCTrustAccessInput{},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(string(b), qt.Contains, `"issuer_url":"https://123456789012.tokens.sts.global.api.aws"`)
}
