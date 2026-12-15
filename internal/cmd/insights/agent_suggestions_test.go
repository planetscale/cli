package insights

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"

	qt "github.com/frankban/quicktest"
)

func testSuggestion(state string) *ps.InsightsAgentSuggestion {
	cost := int64(-1250)
	return &ps.InsightsAgentSuggestion{
		ID:                    "sugg1",
		Kind:                  "cluster_size",
		Target:                &ps.InsightsAgentSuggestionTarget{Type: "shard", Name: "main", Shard: "-80"},
		ProposedValue:         "PS_10",
		CurrentCluster:        &ps.InsightsAgentSuggestionClusterSize{DisplayName: "PS-20"},
		ProposedCluster:       &ps.InsightsAgentSuggestionClusterSize{DisplayName: "PS-10"},
		Risk:                  "low",
		MonthlyCostDeltaCents: &cost,
		State:                 state,
	}
}

func TestInsights_AgentSuggestionsCmd(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{
		ListSuggestionsFn: func(ctx context.Context, req *ps.ListInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error) {
			c.Assert(req.Organization, qt.Equals, "planetscale")
			c.Assert(req.Database, qt.Equals, "mydb")
			c.Assert(req.Branch, qt.Equals, "main")
			c.Assert(req.Number, qt.Equals, 13)
			return []*ps.InsightsAgentSuggestion{testSuggestion("open")}, nil
		},
	}

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentSuggestionsCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "13"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListSuggestionsFnInvoked, qt.IsTrue)

	var out []map[string]any
	c.Assert(json.Unmarshal(buf.Bytes(), &out), qt.IsNil)
	c.Assert(out, qt.HasLen, 1)
	c.Assert(out[0]["id"], qt.Equals, "sugg1")
	c.Assert(out[0]["monthly_cost_delta_cents"], qt.Equals, float64(-1250))
}

func TestInsights_AgentSuggestionsCmd_Human(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{
		ListSuggestionsFn: func(ctx context.Context, req *ps.ListInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error) {
			return []*ps.InsightsAgentSuggestion{testSuggestion("open")}, nil
		},
	}

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.Human, &ps.Client{InsightsAgent: svc})

	cmd := AgentSuggestionsCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "13"})
	c.Assert(cmd.Execute(), qt.IsNil)

	out := buf.String()
	c.Assert(out, qt.Contains, "main/-80")
	c.Assert(out, qt.Contains, "PS-20")
	c.Assert(out, qt.Contains, "PS-10")
	c.Assert(out, qt.Contains, "-$12.50")
}

func TestInsights_AgentSuggestionAcceptCmd(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{
		AcceptSuggestionsFn: func(ctx context.Context, req *ps.AcceptInsightsAgentSuggestionsRequest) ([]*ps.InsightsAgentSuggestion, error) {
			c.Assert(req.Number, qt.Equals, 13)
			c.Assert(req.IDs, qt.DeepEquals, []string{"sugg1", "sugg2"})
			return []*ps.InsightsAgentSuggestion{testSuggestion("queued")}, nil
		},
	}

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentSuggestionsCmd(ch)
	cmd.SetArgs([]string{"accept", "mydb", "main", "13", "sugg1", "sugg2", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.AcceptSuggestionsFnInvoked, qt.IsTrue)

	var out []map[string]any
	c.Assert(json.Unmarshal(buf.Bytes(), &out), qt.IsNil)
	c.Assert(out[0]["state"], qt.Equals, "queued")
}

func TestInsights_AgentSuggestionAcceptCmd_RequiresForceInJSON(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{}
	ch := testHelper(&bytes.Buffer{}, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentSuggestionsCmd(ch)
	cmd.SetArgs([]string{"accept", "mydb", "main", "13", "sugg1"})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, `cannot accept suggestions .*run with --force.*`)
	c.Assert(svc.AcceptSuggestionsFnInvoked, qt.IsFalse)
}

func TestInsights_AgentSuggestionDismissCmd(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{
		DismissSuggestionFn: func(ctx context.Context, req *ps.DismissInsightsAgentSuggestionRequest) (*ps.InsightsAgentSuggestion, error) {
			c.Assert(req.Number, qt.Equals, 13)
			c.Assert(req.ID, qt.Equals, "sugg1")
			return testSuggestion("dismissed"), nil
		},
	}

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentSuggestionsCmd(ch)
	cmd.SetArgs([]string{"dismiss", "mydb", "main", "13", "sugg1", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.DismissSuggestionFnInvoked, qt.IsTrue)

	var out map[string]any
	c.Assert(json.Unmarshal(buf.Bytes(), &out), qt.IsNil)
	c.Assert(out["state"], qt.Equals, "dismissed")
}

func TestInsights_AgentRunCreateCmd_BranchTuning(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{
		CreateRunFn: func(ctx context.Context, req *ps.CreateInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
			c.Assert(req.RunType, qt.Equals, "branch_tuning")
			c.Assert(req.QueryPatterns, qt.IsNil)
			c.Assert(req.SchemaRecommendations, qt.IsNil)
			return &ps.InsightsAgentRun{Number: 13, RunType: "branch_tuning", State: "pending"}, nil
		},
	}

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentRunCreateCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "--branch-tuning", "--force"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.CreateRunFnInvoked, qt.IsTrue)

	var out map[string]any
	c.Assert(json.Unmarshal(buf.Bytes(), &out), qt.IsNil)
	c.Assert(out["run_type"], qt.Equals, "branch_tuning")
}

func TestInsights_AgentRunCreateCmd_RequiresTarget(t *testing.T) {
	c := qt.New(t)

	svc := &mock.InsightsAgentService{}
	ch := testHelper(&bytes.Buffer{}, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentRunCreateCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "--branch-tuning=false", "--force"})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, `pass --fingerprint, --schema-recommendation, or --branch-tuning`)
	c.Assert(svc.CreateRunFnInvoked, qt.IsFalse)
}
