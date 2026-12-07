package webhook

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func EventTypesCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "event-types [database]",
		Short: "List available webhook event types",
		Long: `List webhook event types available in an organization, or the types a database supports.

Without a database argument, lists every event type available in the organization
and the database kinds that support it. With a database, lists the event types
that database supports.`,
		Example: `  pscale webhook event-types --org example
  pscale webhook event-types example-db --org example`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization

			client, err := ch.Client()
			if err != nil {
				return err
			}

			if len(args) == 0 {
				end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching webhook event types for %s", printer.BoldBlue(org)))
				defer end()

				eventTypes, err := client.Webhooks.ListOrganizationEventTypes(ctx, &ps.ListOrganizationWebhookEventTypesRequest{
					Organization: org,
				})
				if err != nil {
					switch cmdutil.ErrCode(err) {
					case ps.ErrNotFound:
						return fmt.Errorf("organization %s does not exist", printer.BoldBlue(org))
					default:
						return cmdutil.HandleError(err)
					}
				}

				end()

				if len(eventTypes) == 0 && ch.Printer.Format() == printer.Human {
					ch.Printer.Printf("No webhook event types available in organization %s.\n", printer.BoldBlue(org))
					return nil
				}

				return ch.Printer.PrintResource(toOrgWebhookEventTypes(eventTypes))
			}

			database := args[0]
			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching webhook event types for %s", printer.BoldBlue(database)))
			defer end()

			eventTypes, err := client.Webhooks.ListEventTypes(ctx, &ps.ListWebhookEventTypesRequest{
				Organization: org,
				Database:     database,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s does not exist in organization %s",
						printer.BoldBlue(database), printer.BoldBlue(org))
				default:
					return cmdutil.HandleError(err)
				}
			}

			end()

			if len(eventTypes) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No webhook event types available for database %s.\n", printer.BoldBlue(database))
				return nil
			}

			return ch.Printer.PrintResource(toDatabaseWebhookEventTypes(eventTypes))
		},
	}

	return cmd
}

type orgWebhookEventType struct {
	Name          string `header:"name" json:"name"`
	Description   string `header:"description" json:"description"`
	DatabaseKinds string `header:"database kinds" json:"database_kinds"`

	orig *ps.WebhookEventType
}

func (e *orgWebhookEventType) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(e.orig, "", "  ")
}

func toOrgWebhookEventType(eventType *ps.WebhookEventType) *orgWebhookEventType {
	return &orgWebhookEventType{
		Name:          eventType.Name,
		Description:   eventType.Description,
		DatabaseKinds: strings.Join(eventType.DatabaseKinds, ", "),
		orig:          eventType,
	}
}

func toOrgWebhookEventTypes(eventTypes []*ps.WebhookEventType) []*orgWebhookEventType {
	results := make([]*orgWebhookEventType, 0, len(eventTypes))
	for _, eventType := range eventTypes {
		results = append(results, toOrgWebhookEventType(eventType))
	}
	return results
}

type databaseWebhookEventType struct {
	Name        string `header:"name" json:"name"`
	Description string `header:"description" json:"description"`

	orig *ps.WebhookEventType
}

func (e *databaseWebhookEventType) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(e.orig, "", "  ")
}

func toDatabaseWebhookEventType(eventType *ps.WebhookEventType) *databaseWebhookEventType {
	return &databaseWebhookEventType{
		Name:        eventType.Name,
		Description: eventType.Description,
		orig:        eventType,
	}
}

func toDatabaseWebhookEventTypes(eventTypes []*ps.WebhookEventType) []*databaseWebhookEventType {
	results := make([]*databaseWebhookEventType, 0, len(eventTypes))
	for _, eventType := range eventTypes {
		results = append(results, toDatabaseWebhookEventType(eventType))
	}
	return results
}
