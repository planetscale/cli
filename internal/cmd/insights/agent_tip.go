package insights

import (
	"context"
	"fmt"

	"github.com/fatih/color"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// printAgentTip ends human output with a pointer to Insights Agent for one
// finding: the command that starts a run when the organization allows runs,
// and the Insights Agent page otherwise. target holds the run's selector
// flags, such as "--fingerprint <fp> --keyspace <ks>". An empty branch means
// the database's default branch.
func printAgentTip(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, database, branch, target string) {
	if ch.Printer.Format() != printer.Human {
		return
	}

	organization := ch.Config.Organization
	if branch == "" {
		db, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{Organization: organization, Database: database})
		if err != nil || db.DefaultBranch == "" {
			return
		}
		branch = db.DefaultBranch
	}

	tip := fmt.Sprintf("Tip: Insights Agent can investigate this and open a pull request with a fix (runs are billed): %s/%s/%s/%s/insights/agent",
		cmdutil.ApplicationURL, organization, database, branch)
	org, err := client.Organizations.Get(ctx, &ps.GetOrganizationRequest{Organization: organization})
	if err == nil && org.AllowInsightsAgent {
		tip = fmt.Sprintf("Tip: to have Insights Agent fix this and open a pull request (a billed run), run: pscale insights agent runs create %s %s --org %s %s",
			database, branch, organization, target)
	}

	ch.Printer.Printf("\n%s\n", color.New(color.Faint).Sprint(tip))
}
