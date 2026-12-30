package database

import (
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// EventCmd lists stored database events.
func EventCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "event <command>",
		Short: "List database events",
		Long: `List a database's stored events of one type, newest first.

Event types match webhook event names. Use "pscale webhook event-types" to see
the types a database supports.`,
	}

	cmd.AddCommand(EventListCmd(ch))
	return cmd
}

func EventListCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		eventType     string
		branch        string
		startingAfter string
		endingBefore  string
		limit         int
	}

	cmd := &cobra.Command{
		Use:     "list <database>",
		Short:   "List a database's events of one type",
		Aliases: []string{"ls"},
		Example: `  pscale database event list example-db --org example --type branch.ready
  pscale database event list example-db --org example --type branch.ready --branch main`,
		Args: cmdutil.RequiredArgs("database"),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return cmdutil.DatabaseCompletionFunc(ch, cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database := args[0]
			org := ch.Config.Organization

			if flags.eventType == "" {
				return fmt.Errorf("--type is required")
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching %s events for %s...", printer.BoldBlue(flags.eventType), printer.BoldBlue(database)))
			defer end()

			events, err := client.Events.List(ctx, &ps.ListEventsRequest{
				Organization: org,
				Database:     database,
				Type:         flags.eventType,
				Branch:       flags.branch,
			}, ps.WithStartingAfter(flags.startingAfter), ps.WithEndingBefore(flags.endingBefore), ps.WithLimit(flags.limit))
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s does not exist in organization %s, or events are unavailable",
						printer.BoldBlue(database), printer.BoldBlue(org))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if len(events) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No %s events for database %s.\n", printer.BoldBlue(flags.eventType), printer.BoldBlue(database))
				return nil
			}

			return ch.Printer.PrintResource(toDatabaseEvents(events))
		},
	}

	cmd.Flags().StringVar(&flags.eventType, "type", "", "The event type (required)")
	cmd.Flags().StringVar(&flags.branch, "branch", "", "Only events for this branch")
	cmd.Flags().StringVar(&flags.startingAfter, "starting-after", "", "Public ID to start after (for pagination)")
	cmd.Flags().StringVar(&flags.endingBefore, "ending-before", "", "Public ID to end before (for pagination)")
	cmd.Flags().IntVar(&flags.limit, "limit", 0, "Number of results to return (max 100)")
	return cmd
}

type databaseEvent struct {
	ID         string `header:"id" json:"id"`
	Type       string `header:"type" json:"type"`
	OccurredAt int64  `header:"occurred_at,timestamp(ms|utc|RFC3339)" json:"occurred_at"`

	orig *ps.DatabaseEvent
}

func (e *databaseEvent) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(e.orig, "", "  ")
}

func (e *databaseEvent) MarshalCSVValue() interface{} {
	return []*databaseEvent{e}
}

func toDatabaseEvent(event *ps.DatabaseEvent) *databaseEvent {
	return &databaseEvent{
		ID:         event.ID,
		Type:       event.Payload.Event,
		OccurredAt: printer.GetMilliseconds(event.OccurredAt),
		orig:       event,
	}
}

func toDatabaseEvents(events []*ps.DatabaseEvent) []*databaseEvent {
	out := make([]*databaseEvent, 0, len(events))
	for _, event := range events {
		out = append(out, toDatabaseEvent(event))
	}
	return out
}
