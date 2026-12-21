package insights

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// AgentCmd groups the Insights Agent run and schedule commands.
func AgentCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent <command>",
		Short: "Start and review Insights Agent runs, suggestions, and schedules",
		Long: `The Insights Agent reviews slow queries or implements schema recommendations
against the repository connected to a database, and opens a pull request with
the changes it makes. It also tunes branches: a branch tuning run suggests
cluster size, replica, and parameter changes that you review and accept.

Runs belong to a branch. Each run reviews up to five slow query patterns,
implements up to five schema recommendations, or tunes that branch.`,
	}

	cmd.AddCommand(AgentRunsCmd(ch))
	cmd.AddCommand(AgentSuggestionsCmd(ch))
	cmd.AddCommand(AgentSchedulesCmd(ch))

	return cmd
}

func parseRunNumber(arg string) (int, error) {
	number, err := strconv.Atoi(arg)
	if err != nil || number < 1 {
		return 0, fmt.Errorf("invalid run number %q", arg)
	}
	return number, nil
}

func agentRunNotFoundError(ch *cmdutil.Helper, err error, database, branch string, number int) error {
	return runNotFoundError(ch, err, database, branch, number, "or the Insights Agent is not enabled for the organization")
}

// runNotFoundError maps a not-found API error to a missing run, followed by
// the other causes that also answer with not found.
func runNotFoundError(ch *cmdutil.Helper, err error, database, branch string, number int, otherCauses string) error {
	if cmdutil.ErrCode(err) != ps.ErrNotFound {
		return cmdutil.HandleError(err)
	}
	return fmt.Errorf("run %s does not exist on branch %s of database %s (organization: %s), %s",
		printer.BoldBlue(fmt.Sprintf("#%d", number)), printer.BoldBlue(branch), printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization), otherCauses)
}

func agentNotFoundError(ch *cmdutil.Helper, err error, database, branch string) error {
	return featureNotFoundError(ch, err, database, branch, "the Insights Agent is not enabled for the organization")
}
