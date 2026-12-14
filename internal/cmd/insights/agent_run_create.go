package insights

import (
	"errors"
	"fmt"
	"os"

	"github.com/AlecAivazis/survey/v2"
	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// AgentRunCreateCmd starts an Insights Agent run on a branch.
func AgentRunCreateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		fingerprints          []string
		keyspace              string
		schemaRecommendations []int
		branchTuning          bool
		force                 bool
	}

	cmd := &cobra.Command{
		Use:   "create <database> <branch>",
		Short: "Start an Insights Agent run that reviews slow queries, implements schema recommendations, or tunes a branch",
		Long: `Start an Insights Agent run on a branch.

Pass up to five slow query fingerprints with --fingerprint and their --keyspace
to review slow queries, or up to five schema recommendation numbers with
--schema-recommendation to implement them. Find fingerprints with
"pscale insights queries" and recommendation numbers with
"pscale insights recommendations". These runs need a repository connected to
the database, and the agent opens a pull request against it with the changes
it makes.

Pass --branch-tuning to review the branch's load over the last 7 days and
suggest cluster size, replica, and parameter changes. A branch tuning run needs
no repository and opens no pull request. Nothing changes until you accept a
suggestion with "pscale insights agent suggestions accept".

The command asks for confirmation before starting a run. Pass --force to skip it.`,
		Example: `  pscale insights agent runs create mydb main --org myorg --fingerprint 59801dae501c --keyspace mydb
  pscale insights agent runs create mydb main --org myorg --schema-recommendation 3,4
  pscale insights agent runs create mydb main --org myorg --schema-recommendation 3 --force --format json
  pscale insights agent runs create mydb main --org myorg --branch-tuning`,
		Args: cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			if len(flags.fingerprints) == 0 && len(flags.schemaRecommendations) == 0 && !flags.branchTuning {
				return errors.New("pass --fingerprint, --schema-recommendation, or --branch-tuning")
			}

			if !flags.force {
				prompt := "Start an Insights Agent run? The agent may open a pull request."
				if flags.branchTuning {
					prompt = "Start a branch tuning run? Nothing changes until you accept a suggestion."
				}
				if err := confirmAction(ch, "start an Insights Agent run", prompt); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			request := &ps.CreateInsightsAgentRunRequest{
				Organization:          ch.Config.Organization,
				Database:              database,
				Branch:                branch,
				SchemaRecommendations: flags.schemaRecommendations,
			}
			if flags.branchTuning {
				request.RunType = "branch_tuning"
			}
			for _, fingerprint := range flags.fingerprints {
				request.QueryPatterns = append(request.QueryPatterns, &ps.InsightsAgentQueryPattern{
					Fingerprint: fingerprint,
					Keyspace:    flags.keyspace,
				})
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Starting an Insights Agent run on %s/%s...",
				printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			run, err := client.InsightsAgent.CreateRun(ctx, request)
			if err != nil {
				return agentNotFoundError(ch, err, database, branch)
			}
			end()

			switch ch.Printer.Format() {
			case printer.JSON:
				return ch.Printer.PrintJSON(run)
			case printer.Human:
				ch.Printer.Printf("Insights Agent run %s was started on %s/%s.\n",
					printer.BoldBlue(fmt.Sprintf("#%d", run.Number)), printer.BoldBlue(database), printer.BoldBlue(branch))
				ch.Printer.Printf("Follow it with: pscale insights agent runs show %s %s %d --org %s\n",
					database, branch, run.Number, ch.Config.Organization)
				if flags.branchTuning {
					ch.Printer.Printf("Review its suggestions with: pscale insights agent suggestions %s %s %d --org %s\n",
						database, branch, run.Number, ch.Config.Organization)
				}
				return nil
			default:
				return ch.Printer.PrintResource([]*AgentRunRow{agentRunRow(run)})
			}
		},
	}

	cmd.Flags().StringSliceVar(&flags.fingerprints, "fingerprint", nil, "Fingerprint of a slow query to review (repeat or comma-separate)")
	cmd.Flags().StringVar(&flags.keyspace, "keyspace", "", "Keyspace of the --fingerprint queries")
	cmd.Flags().IntSliceVar(&flags.schemaRecommendations, "schema-recommendation", nil, "Number of a schema recommendation to implement (repeat or comma-separate)")
	cmd.Flags().BoolVar(&flags.branchTuning, "branch-tuning", false, "Suggest cluster size, replica, and parameter changes for the branch")
	cmd.Flags().BoolVar(&flags.force, "force", false, "Start the run without confirmation")
	cmd.MarkFlagsRequiredTogether("fingerprint", "keyspace")
	cmd.MarkFlagsOneRequired("fingerprint", "schema-recommendation", "branch-tuning")
	cmd.MarkFlagsMutuallyExclusive("fingerprint", "schema-recommendation", "branch-tuning")

	return cmd
}

// confirmAction asks before an action that needs --force outside an
// interactive human session.
func confirmAction(ch *cmdutil.Helper, action, message string) error {
	if ch.Printer.Format() != printer.Human {
		return fmt.Errorf(`cannot %s with the output format "%s" (run with --force to override)`, action, ch.Printer.Format())
	}
	if !printer.IsTTY {
		return fmt.Errorf("cannot %s without confirmation (run with --force to override)", action)
	}

	prompt := &survey.Confirm{
		Message: message,
		Default: false,
	}
	var confirm bool
	if err := survey.AskOne(prompt, &confirm); err != nil {
		if err == terminal.InterruptErr {
			os.Exit(0)
		}
		return err
	}
	if !confirm {
		return fmt.Errorf("not confirmed, did not %s", action)
	}
	return nil
}
