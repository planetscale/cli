package insights

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

const tuningRunNotFound = "is not a branch tuning run, or branch tuning is not enabled for the organization"

// AgentSuggestionRow is a branch tuning suggestion formatted for table output.
type AgentSuggestionRow struct {
	ID               string `header:"id" json:"id"`
	Kind             string `header:"kind" json:"kind"`
	Target           string `header:"target" json:"target"`
	Parameter        string `header:"parameter" json:"parameter"`
	Current          string `header:"current" json:"current"`
	Proposed         string `header:"proposed" json:"proposed"`
	Risk             string `header:"risk" json:"risk"`
	Restart          bool   `header:"restart" json:"restart_required"`
	MonthlyCostDelta string `header:"monthly_cost_delta" json:"monthly_cost_delta"`
	State            string `header:"state" json:"state"`
	ExpiresAt        int64  `header:"expires_at,timestamp(ms|utc|RFC3339)" json:"expires_at"`
}

// AgentSuggestionsCmd lists the suggestions of a branch tuning run.
func AgentSuggestionsCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "suggestions <database> <branch> <run-number>",
		Short:   "List the suggestions of a branch tuning run",
		Aliases: []string{"suggestion"},
		Long: `List the cluster size, replica, and parameter changes a branch tuning run
suggests. Nothing changes until you accept a suggestion with
"pscale insights agent suggestions accept". Open and failed suggestions can be
accepted or dismissed until they expire.`,
		Example: `  pscale insights agent suggestions mydb main 13 --org myorg
  pscale insights agent suggestions mydb main 13 --org myorg --format json`,
		Args: cmdutil.RequiredArgs("database", "branch", "run-number"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]
			number, err := parseRunNumber(args[2])
			if err != nil {
				return err
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching suggestions of run #%d for %s/%s...",
				number, printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			suggestions, err := client.InsightsAgent.ListSuggestions(ctx, &ps.ListInsightsAgentSuggestionsRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Number:       number,
			})
			if err != nil {
				return runNotFoundError(ch, err, database, branch, number, tuningRunNotFound)
			}
			end()

			if len(suggestions) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Run %s on %s/%s has no suggestions.\n",
					printer.BoldBlue(fmt.Sprintf("#%d", number)), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			if ch.Printer.Format() == printer.JSON {
				return ch.Printer.PrintJSON(suggestions)
			}
			return ch.Printer.PrintResource(agentSuggestionRows(suggestions))
		},
	}

	cmd.AddCommand(AgentSuggestionAcceptCmd(ch))
	cmd.AddCommand(AgentSuggestionDismissCmd(ch))

	return cmd
}

func agentSuggestionRows(suggestions []*ps.InsightsAgentSuggestion) []*AgentSuggestionRow {
	rows := make([]*AgentSuggestionRow, 0, len(suggestions))
	for _, s := range suggestions {
		rows = append(rows, &AgentSuggestionRow{
			ID:               s.ID,
			Kind:             s.Kind,
			Target:           suggestionTarget(s),
			Parameter:        suggestionParameter(s),
			Current:          suggestionCurrent(s),
			Proposed:         suggestionProposed(s),
			Risk:             s.Risk,
			Restart:          s.RestartRequired,
			MonthlyCostDelta: formatCostDelta(s.MonthlyCostDeltaCents),
			State:            s.State,
			ExpiresAt:        printer.GetMilliseconds(s.ExpiresAt),
		})
	}
	return rows
}

// suggestionTarget names what a suggestion changes: cluster, vtgate, a
// keyspace, or keyspace/shard.
func suggestionTarget(s *ps.InsightsAgentSuggestion) string {
	if s.Target == nil {
		return ""
	}
	switch s.Target.Type {
	case "keyspace":
		return s.Target.Name
	case "shard":
		return s.Target.Name + "/" + s.Target.Shard
	default:
		return s.Target.Type
	}
}

func suggestionParameter(s *ps.InsightsAgentSuggestion) string {
	if s.Parameter == nil {
		return ""
	}
	return s.Parameter.Namespace + "." + s.Parameter.Name
}

// suggestionChange describes a suggestion in one line, such as
// "main mysqld.innodb_buffer_pool_size: 1G -> 2G".
func suggestionChange(s *ps.InsightsAgentSuggestion) string {
	setting := suggestionParameter(s)
	if setting == "" {
		setting = s.Kind
	}
	return fmt.Sprintf("%s %s: %s -> %s", suggestionTarget(s), setting, suggestionCurrent(s), suggestionProposed(s))
}

func suggestionCurrent(s *ps.InsightsAgentSuggestion) string {
	if s.CurrentCluster != nil {
		return s.CurrentCluster.DisplayName
	}
	if s.CurrentValue != nil {
		return *s.CurrentValue
	}
	return ""
}

func suggestionProposed(s *ps.InsightsAgentSuggestion) string {
	if s.ProposedCluster != nil {
		return s.ProposedCluster.DisplayName
	}
	return s.ProposedValue
}

// formatCostDelta formats a monthly cost change in cents as signed dollars.
func formatCostDelta(cents *int64) string {
	if cents == nil {
		return ""
	}
	sign, value := "+", *cents
	if value < 0 {
		sign, value = "-", -value
	}
	return fmt.Sprintf("%s$%d.%02d", sign, value/100, value%100)
}
