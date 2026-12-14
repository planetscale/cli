package insights

import (
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

// AgentSuggestionAcceptCmd accepts suggestions from a branch tuning run.
func AgentSuggestionAcceptCmd(ch *cmdutil.Helper) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "accept <database> <branch> <run-number> <id>...",
		Short: "Accept suggestions from a branch tuning run",
		Long: `Accept one or more open or failed suggestions from a branch tuning run.
Accepting queues branch changes, and some of them restart the database. Find
suggestion ids with "pscale insights agent suggestions".

The command asks for confirmation. Pass --force to skip it.`,
		Example: `  pscale insights agent suggestions accept mydb main 13 sugg_abc123 --org myorg
  pscale insights agent suggestions accept mydb main 13 sugg_abc123 sugg_def456 --org myorg --force --format json`,
		Args: cmdutil.RequiredArgs("database", "branch", "run-number", "id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch, ids := args[0], args[1], args[3:]
			number, err := parseRunNumber(args[2])
			if err != nil {
				return err
			}

			if !force {
				prompt := fmt.Sprintf("Accept %d suggestion(s)? This queues branch changes, and some may restart the database.", len(ids))
				if err := confirmAction(ch, "accept suggestions", prompt); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Accepting suggestions of run #%d on %s/%s...",
				number, printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			suggestions, err := client.InsightsAgent.AcceptSuggestions(ctx, &ps.AcceptInsightsAgentSuggestionsRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Number:       number,
				IDs:          ids,
			})
			if err != nil {
				return runNotFoundError(ch, err, database, branch, number, tuningRunNotFound)
			}
			end()

			switch ch.Printer.Format() {
			case printer.JSON:
				return ch.Printer.PrintJSON(suggestions)
			case printer.Human:
				ch.Printer.Printf("Accepted %d suggestion(s) from run %s on %s/%s:\n", len(suggestions),
					printer.BoldBlue(fmt.Sprintf("#%d", number)), printer.BoldBlue(database), printer.BoldBlue(branch))
				for _, s := range suggestions {
					ch.Printer.Printf("  %s  %s (%s)\n", s.ID, suggestionChange(s), s.State)
				}
				if follow := followCommands(ch, database, branch, suggestions); len(follow) > 0 {
					ch.Printer.Println("\nFollow the changes with:")
					for _, command := range follow {
						ch.Printer.Println("  " + command)
					}
				}
				return nil
			default:
				return ch.Printer.PrintResource(agentSuggestionRows(suggestions))
			}
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Accept without confirmation")

	return cmd
}

// followCommands lists the commands that track the changes accepted
// suggestions queue, once each.
func followCommands(ch *cmdutil.Helper, database, branch string, suggestions []*ps.InsightsAgentSuggestion) []string {
	var commands []string
	for _, s := range suggestions {
		if s.Target == nil {
			continue
		}
		var command string
		switch s.Target.Type {
		case "cluster":
			command = fmt.Sprintf("pscale branch resize status %s %s", database, branch)
		case "keyspace", "shard":
			if s.Kind == "parameter" {
				command = fmt.Sprintf("pscale keyspace parameters changes list %s %s %s", database, branch, s.Target.Name)
			} else {
				command = fmt.Sprintf("pscale keyspace resize status %s %s %s", database, branch, s.Target.Name)
			}
		case "vtgate":
			if s.Kind == "parameter" {
				command = fmt.Sprintf("pscale branch vtgate changes list %s %s", database, branch)
			} else {
				command = fmt.Sprintf("pscale branch vtgate resize status %s %s", database, branch)
			}
		default:
			continue
		}
		command += " --org " + ch.Config.Organization
		if !slices.Contains(commands, command) {
			commands = append(commands, command)
		}
	}
	return commands
}
