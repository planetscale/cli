package insights

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// AgentSuggestionDismissCmd dismisses a suggestion from a branch tuning run.
func AgentSuggestionDismissCmd(ch *cmdutil.Helper) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "dismiss <database> <branch> <run-number> <id>",
		Short:   "Dismiss a suggestion from a branch tuning run",
		Example: `  pscale insights agent suggestions dismiss mydb main 13 sugg_abc123 --org myorg --force`,
		Args:    cmdutil.ExactArgs("database", "branch", "run-number", "id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch, id := args[0], args[1], args[3]
			number, err := parseRunNumber(args[2])
			if err != nil {
				return err
			}

			if !force {
				if err := ch.Printer.ConfirmCommand(id, "dismiss suggestion", "dismissal of suggestion"); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Dismissing suggestion %s of run #%d on %s/%s...",
				printer.BoldBlue(id), number, printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			suggestion, err := client.InsightsAgent.DismissSuggestion(ctx, &ps.DismissInsightsAgentSuggestionRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Number:       number,
				ID:           id,
			})
			if err != nil {
				return runNotFoundError(ch, err, database, branch, number,
					"has no suggestion "+printer.BoldBlue(id)+", "+tuningRunNotFound)
			}
			end()

			switch ch.Printer.Format() {
			case printer.JSON:
				return ch.Printer.PrintJSON(suggestion)
			case printer.Human:
				ch.Printer.Printf("Suggestion %s of run %s on %s/%s was dismissed.\n", printer.BoldBlue(id),
					printer.BoldBlue(fmt.Sprintf("#%d", number)), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			default:
				return ch.Printer.PrintResource(agentSuggestionRows([]*ps.InsightsAgentSuggestion{suggestion}))
			}
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Dismiss without confirmation")

	return cmd
}
