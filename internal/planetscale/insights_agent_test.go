package planetscale

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestInsightsAgent_RateRun(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPut)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/planetscale-go-test-db/branches/main/insights/agent/runs/12/feedback")
		body, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		c.Assert(string(body), qt.JSONEquals, map[string]any{"rating": "not_useful", "reason": "too_risky"})

		_, err = w.Write([]byte(`{"rating":"not_useful","reason":"too_risky","note":null,"created_at":"2026-11-19T10:00:00.000Z","updated_at":"2026-11-19T10:00:00.000Z"}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	feedback, err := client.InsightsAgent.RateRun(context.Background(), &RateInsightsAgentRunRequest{
		Organization: testOrg,
		Database:     testDatabase,
		Branch:       "main",
		Number:       12,
		Rating:       "not_useful",
		Reason:       "too_risky",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(feedback.Rating, qt.Equals, "not_useful")
	c.Assert(feedback.Reason, qt.Equals, "too_risky")
}

const testSuggestionJSON = `{"id":"sugg1","kind":"cluster_size","target":{"type":"keyspace","name":"main","shard":null},"parameter":null,"current_value":"PS_10","proposed_value":"PS_20","current_cluster":{"display_name":"PS-10","sort_order":10,"metal":false},"proposed_cluster":{"display_name":"PS-20","sort_order":20,"metal":false},"rationale":"CPU is high.","evidence":[{"metric":"cpu","statistic":"p95","value":91.5,"unit":"percent"}],"risk":"low","restart_required":false,"monthly_cost_delta_cents":3900,"state":"%s","expires_at":"2026-12-21T10:00:00.000Z","error":null,"superseded_by_run_number":null,"created_at":"2026-12-14T10:00:00.000Z","updated_at":"2026-12-14T10:00:00.000Z"}`

func TestInsightsAgent_CreateBranchTuningRun(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/planetscale-go-test-db/branches/main/insights/agent/runs")
		body, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		c.Assert(string(body), qt.JSONEquals, map[string]any{"run_type": "branch_tuning"})

		w.WriteHeader(http.StatusCreated)
		_, err = w.Write([]byte(`{"id":"run1","number":13,"run_type":"branch_tuning","state":"pending","suggestions":[],"created_at":"2026-12-14T10:00:00.000Z","updated_at":"2026-12-14T10:00:00.000Z"}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	run, err := client.InsightsAgent.CreateRun(context.Background(), &CreateInsightsAgentRunRequest{
		Organization: testOrg,
		Database:     testDatabase,
		Branch:       "main",
		RunType:      "branch_tuning",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(run.Number, qt.Equals, 13)
	c.Assert(run.RunType, qt.Equals, "branch_tuning")
}

func TestInsightsAgent_ListSuggestions(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/planetscale-go-test-db/branches/main/insights/agent/runs/13/suggestions")

		_, err := w.Write([]byte("[" + fmt.Sprintf(testSuggestionJSON, "open") + "]"))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	suggestions, err := client.InsightsAgent.ListSuggestions(context.Background(), &ListInsightsAgentSuggestionsRequest{
		Organization: testOrg,
		Database:     testDatabase,
		Branch:       "main",
		Number:       13,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(suggestions, qt.HasLen, 1)
	s := suggestions[0]
	c.Assert(s.ID, qt.Equals, "sugg1")
	c.Assert(s.Target.Name, qt.Equals, "main")
	c.Assert(s.ProposedCluster.DisplayName, qt.Equals, "PS-20")
	c.Assert(*s.MonthlyCostDeltaCents, qt.Equals, int64(3900))
	c.Assert(s.Evidence[0].Value, qt.Equals, 91.5)
	c.Assert(s.Parameter, qt.IsNil)
}

func TestInsightsAgent_AcceptSuggestions(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/planetscale-go-test-db/branches/main/insights/agent/runs/13/suggestions/accept")
		body, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		c.Assert(string(body), qt.JSONEquals, map[string]any{"ids": []any{"sugg1", "sugg2"}})

		_, err = w.Write([]byte("[" + fmt.Sprintf(testSuggestionJSON, "queued") + "]"))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	suggestions, err := client.InsightsAgent.AcceptSuggestions(context.Background(), &AcceptInsightsAgentSuggestionsRequest{
		Organization: testOrg,
		Database:     testDatabase,
		Branch:       "main",
		Number:       13,
		IDs:          []string{"sugg1", "sugg2"},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(suggestions, qt.HasLen, 1)
	c.Assert(suggestions[0].State, qt.Equals, "queued")
}

func TestInsightsAgent_DismissSuggestion(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/planetscale-go-test-db/branches/main/insights/agent/runs/13/suggestions/sugg1/dismiss")

		_, err := w.Write([]byte(fmt.Sprintf(testSuggestionJSON, "dismissed")))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	suggestion, err := client.InsightsAgent.DismissSuggestion(context.Background(), &DismissInsightsAgentSuggestionRequest{
		Organization: testOrg,
		Database:     testDatabase,
		Branch:       "main",
		Number:       13,
		ID:           "sugg1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(suggestion.State, qt.Equals, "dismissed")
}
