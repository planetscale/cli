package insights

import (
	"context"
	"fmt"

	"github.com/fatih/color"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// printAgentTip ends human output with the command that starts an Insights
// Agent run for one finding. target holds the run's selector flags, such as
// "--fingerprint <fp> --keyspace <ks>". An empty branch means the database's
// default branch. The tip is omitted when the organization does not allow
// Insights Agent or a lookup fails.
func printAgentTip(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, database, branch, target string) {
	if ch.Printer.Format() != printer.Human {
		return
	}

	org, err := client.Organizations.Get(ctx, &ps.GetOrganizationRequest{Organization: ch.Config.Organization})
	if err != nil || !org.AllowInsightsAgent {
		return
	}

	if branch == "" {
		db, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{Organization: ch.Config.Organization, Database: database})
		if err != nil || db.DefaultBranch == "" {
			return
		}
		branch = db.DefaultBranch
	}

	ch.Printer.Printf("\n%s\n", color.New(color.Faint).Sprintf(
		"Tip: to have Insights Agent fix this and open a pull request, run: pscale insights agent runs create %s %s --org %s %s",
		database, branch, ch.Config.Organization, target))
}

// queryRunFlags selects one query for a run. A query that no keyspace served
// has an empty keyspace, which has to be quoted to stay the flag's argument.
func queryRunFlags(fingerprint, keyspace string) string {
	if keyspace == "" {
		keyspace = "''"
	}
	return fmt.Sprintf("--fingerprint %s --keyspace %s", fingerprint, keyspace)
}
