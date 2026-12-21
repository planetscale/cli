package insights

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"

	qt "github.com/frankban/quicktest"
)

const testRunURL = "https://app.planetscale.com/myorg/mydb/main/insights/agent/runs/12"

func testAgentRunService(c *qt.C, polls ...func() (*ps.InsightsAgentRun, error)) *mock.InsightsAgentService {
	c.Cleanup(func() { agentRunPollInterval = 10 * time.Second })
	agentRunPollInterval = time.Millisecond

	n := 0
	return &mock.InsightsAgentService{
		CreateRunFn: func(ctx context.Context, req *ps.CreateInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
			return &ps.InsightsAgentRun{Number: 12, State: "pending", HtmlURL: testRunURL}, nil
		},
		GetRunFn: func(ctx context.Context, req *ps.GetInsightsAgentRunRequest) (*ps.InsightsAgentRun, error) {
			c.Assert(req.Number, qt.Equals, 12)
			poll := polls[min(n, len(polls)-1)]
			n++
			return poll()
		},
	}
}

func TestInsights_AgentRunCreateCmd_WaitSucceeds(t *testing.T) {
	c := qt.New(t)

	implementing := func() (*ps.InsightsAgentRun, error) {
		return &ps.InsightsAgentRun{Number: 12, State: "running", Stages: []*ps.InsightsAgentRunStage{
			{Name: "analyze", FinishedAt: &time.Time{}},
			{Name: "implement"},
		}}, nil
	}
	svc := testAgentRunService(c,
		implementing,
		implementing,
		func() (*ps.InsightsAgentRun, error) {
			// a blip between polls must not end the wait
			return nil, &ps.Error{Code: ps.ErrInternal, HTTPStatus: http.StatusBadGateway}
		},
		func() (*ps.InsightsAgentRun, error) {
			return &ps.InsightsAgentRun{
				Number:      12,
				State:       "completed",
				Outcome:     "changed",
				HtmlURL:     testRunURL,
				PullRequest: &ps.InsightsAgentPullRequest{URL: "https://github.com/example/app/pull/7"},
			}, nil
		},
	)

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.Human, &ps.Client{InsightsAgent: svc})
	ch.Printer.SetHumanOutput(&buf)

	cmd := AgentRunCreateCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "--schema-recommendation", "3", "--force", "--wait"})
	c.Assert(cmd.Execute(), qt.IsNil)

	out := buf.String()
	c.Assert(strings.Count(out, "stage: implement"), qt.Equals, 1)
	c.Assert(out, qt.Not(qt.Contains), "state: completed")
	c.Assert(out, qt.Contains, "Pull request: https://github.com/example/app/pull/7")
	c.Assert(out, qt.Contains, testRunURL)
}

func TestInsights_AgentRunCreateCmd_WaitFinishedHuman(t *testing.T) {
	tests := []struct {
		name    string
		run     *ps.InsightsAgentRun
		want    string
		notWant string
	}{
		{
			name: "suggestions",
			run:  &ps.InsightsAgentRun{Number: 12, RunType: "branch_tuning", State: "completed", Outcome: "suggestions"},
			want: "Review its suggestions with: pscale insights agent suggestions mydb main 12",
		},
		{
			name:    "no change",
			run:     &ps.InsightsAgentRun{Number: 12, RunType: "branch_tuning", State: "completed", Outcome: "no_change"},
			notWant: "Review its suggestions",
		},
		{
			name: "skipped",
			run:  &ps.InsightsAgentRun{Number: 12, State: "skipped", FailureMessage: "another run is in progress"},
			want: "was skipped: another run is in progress.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			svc := testAgentRunService(c, func() (*ps.InsightsAgentRun, error) { return tt.run, nil })

			var buf bytes.Buffer
			ch := testHelper(&buf, printer.Human, &ps.Client{InsightsAgent: svc})
			ch.Printer.SetHumanOutput(&buf)

			cmd := AgentRunCreateCmd(ch)
			cmd.SetArgs([]string{"mydb", "main", "--branch-tuning", "--force", "--wait"})
			c.Assert(cmd.Execute(), qt.IsNil)

			if tt.want != "" {
				c.Assert(buf.String(), qt.Contains, tt.want)
			}
			if tt.notWant != "" {
				c.Assert(buf.String(), qt.Not(qt.Contains), tt.notWant)
			}
		})
	}
}

func TestInsights_AgentRunCreateCmd_WaitFails(t *testing.T) {
	c := qt.New(t)

	svc := testAgentRunService(c, func() (*ps.InsightsAgentRun, error) {
		return &ps.InsightsAgentRun{Number: 12, State: "failed", FailureMessage: "repository is not connected", HtmlURL: testRunURL}, nil
	})

	var buf bytes.Buffer
	ch := testHelper(&buf, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentRunCreateCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "--schema-recommendation", "3", "--force", "--wait"})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, `Insights Agent run #12 failed: repository is not connected \(`+testRunURL+`\)`)
	c.Assert(buf.String(), qt.Equals, "")
}

func TestInsights_AgentRunCreateCmd_WaitTimesOut(t *testing.T) {
	c := qt.New(t)

	svc := testAgentRunService(c, func() (*ps.InsightsAgentRun, error) {
		return &ps.InsightsAgentRun{Number: 12, State: "running"}, nil
	})

	ch := testHelper(&bytes.Buffer{}, printer.JSON, &ps.Client{InsightsAgent: svc})

	cmd := AgentRunCreateCmd(ch)
	cmd.SetArgs([]string{"mydb", "main", "--branch-tuning", "--force", "--wait", "--wait-timeout", "20ms"})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, `Insights Agent run #12 did not finish within 20ms \(state: running\)\. Follow it with .*`)
}
