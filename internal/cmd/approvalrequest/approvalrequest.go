package approvalrequest

import (
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// OrgCmd manages organization-level approval requests.
func OrgCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "approval-request <command>",
		Short: "List and cancel organization approval requests",
		Long: `List and cancel open approval requests for an organization.

Some organization actions need a second admin before they take effect. List
pending requests and cancel one you created, or any request if you are an
organization admin.`,
	}

	cmd.PersistentFlags().StringVar(&ch.Config.Organization, "org", ch.Config.Organization, "The organization for the current user")
	cmd.MarkPersistentFlagRequired("org")

	cmd.AddCommand(listCmd(ch, "list", cobra.NoArgs))
	cmd.AddCommand(cancelCmd(ch, "cancel <id>", cmdutil.RequiredArgs("id"), func(args []string) string { return args[0] }))
	return cmd
}

// DatabaseCmd manages database-level approval requests.
func DatabaseCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "approval-request <command>",
		Short: "List and cancel database approval requests",
		Long: `List and cancel open approval requests for a database.

Some database actions need a second admin before they take effect. List
pending requests and cancel one you created, or any request if you are an
organization admin.`,
	}

	cmd.AddCommand(listCmd(ch, "list <database>", cmdutil.RequiredArgs("database")))
	cmd.AddCommand(cancelCmd(ch, "cancel <database> <id>", cmdutil.RequiredArgs("database", "id"), func(args []string) string { return args[1] }))
	return cmd
}

// KeyspaceCmd manages keyspace-level approval requests.
func KeyspaceCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "approval-request <command>",
		Short: "List and cancel keyspace approval requests",
		Long: `List and cancel open requests to delete a keyspace.

Deleting a keyspace can need a second admin. List pending requests and cancel
one you created, or any request if you are a database admin.

This command is only supported for Vitess databases.`,
	}

	cmd.AddCommand(listCmd(ch, "list <database> <branch> <keyspace>", cmdutil.RequiredArgs("database", "branch", "keyspace")))
	cmd.AddCommand(cancelCmd(ch, "cancel <database> <branch> <keyspace> <id>", cmdutil.RequiredArgs("database", "branch", "keyspace", "id"), func(args []string) string { return args[3] }))
	return cmd
}

func listCmd(ch *cmdutil.Helper, use string, args cobra.PositionalArgs) *cobra.Command {
	var flags struct {
		page    int
		perPage int
	}

	cmd := &cobra.Command{
		Use:     use,
		Short:   "List open approval requests",
		Aliases: []string{"ls"},
		Args:    args,
		RunE: func(cmd *cobra.Command, cmdArgs []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching approval requests for %s...", printer.BoldBlue(org)))
			defer end()

			var requests []*ps.ApprovalRequest
			switch len(cmdArgs) {
			case 0:
				requests, err = client.ApprovalRequests.ListOrganization(ctx, &ps.ListOrganizationApprovalRequestsRequest{
					Organization: org,
				}, ps.WithPage(flags.page), ps.WithPerPage(flags.perPage))
			case 1:
				requests, err = client.ApprovalRequests.ListDatabase(ctx, &ps.ListDatabaseApprovalRequestsRequest{
					Organization: org,
					Database:     cmdArgs[0],
				}, ps.WithPage(flags.page), ps.WithPerPage(flags.perPage))
			default:
				requests, err = client.ApprovalRequests.ListKeyspace(ctx, &ps.ListKeyspaceApprovalRequestsRequest{
					Organization: org,
					Database:     cmdArgs[0],
					Branch:       cmdArgs[1],
					Keyspace:     cmdArgs[2],
				}, ps.WithPage(flags.page), ps.WithPerPage(flags.perPage))
			}
			if err != nil {
				return notFound(ch, err, cmdArgs)
			}
			end()

			if len(requests) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Println("No open approval requests.")
				return nil
			}

			return ch.Printer.PrintResource(toApprovalRequests(requests))
		},
	}

	cmd.Flags().IntVar(&flags.page, "page", 0, "Page number to fetch")
	cmd.Flags().IntVar(&flags.perPage, "per-page", 100, "Number of results per page")
	return cmd
}

func cancelCmd(ch *cmdutil.Helper, use string, args cobra.PositionalArgs, idFromArgs func([]string) string) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     use,
		Short:   "Cancel an open approval request",
		Aliases: []string{"rm"},
		Args:    args,
		RunE: func(cmd *cobra.Command, cmdArgs []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization
			id := idFromArgs(cmdArgs)

			if !force {
				if err := ch.Printer.ConfirmCommand(id, "cancel approval request", "cancellation of approval request"); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Cancelling approval request %s...", printer.BoldBlue(id)))
			defer end()

			switch len(cmdArgs) {
			case 1:
				err = client.ApprovalRequests.CancelOrganization(ctx, &ps.CancelOrganizationApprovalRequestRequest{
					Organization: org,
					ID:           id,
				})
			case 2:
				err = client.ApprovalRequests.CancelDatabase(ctx, &ps.CancelDatabaseApprovalRequestRequest{
					Organization: org,
					Database:     cmdArgs[0],
					ID:           id,
				})
			default:
				err = client.ApprovalRequests.CancelKeyspace(ctx, &ps.CancelKeyspaceApprovalRequestRequest{
					Organization: org,
					Database:     cmdArgs[0],
					Branch:       cmdArgs[1],
					Keyspace:     cmdArgs[2],
					ID:           id,
				})
			}
			if err != nil {
				return notFound(ch, err, cmdArgs)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Approval request %s was cancelled.\n", printer.BoldBlue(id))
				return nil
			}

			return ch.Printer.PrintResource(map[string]string{
				"result": "approval request cancelled",
				"id":     id,
			})
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Cancel without confirmation")
	return cmd
}

func notFound(ch *cmdutil.Helper, err error, args []string) error {
	switch cmdutil.ErrCode(err) {
	case ps.ErrNotFound:
		switch len(args) {
		case 0:
			return fmt.Errorf("organization %s does not exist, or approval requests are unavailable", printer.BoldBlue(ch.Config.Organization))
		case 1:
			return fmt.Errorf("database %s does not exist in organization %s, or the approval request was not found",
				printer.BoldBlue(args[0]), printer.BoldBlue(ch.Config.Organization))
		case 2:
			return fmt.Errorf("approval request %s does not exist in database %s (organization: %s)",
				printer.BoldBlue(args[1]), printer.BoldBlue(args[0]), printer.BoldBlue(ch.Config.Organization))
		case 3:
			return fmt.Errorf("keyspace %s does not exist on %s/%s, or approval requests are unavailable (organization: %s)",
				printer.BoldBlue(args[2]), printer.BoldBlue(args[0]), printer.BoldBlue(args[1]), printer.BoldBlue(ch.Config.Organization))
		default:
			return fmt.Errorf("approval request %s does not exist on %s/%s/%s (organization: %s)",
				printer.BoldBlue(args[3]), printer.BoldBlue(args[0]), printer.BoldBlue(args[1]), printer.BoldBlue(args[2]), printer.BoldBlue(ch.Config.Organization))
		}
	default:
		return cmdutil.HandleError(err)
	}
}

type approvalRequest struct {
	ID        string `header:"id" json:"id"`
	Action    string `header:"action" json:"action"`
	Target    string `header:"target" json:"target"`
	Actor     string `header:"actor" json:"actor"`
	ExpiresAt int64  `header:"expires_at,timestamp(ms|utc|human)" json:"expires_at"`
	CreatedAt int64  `header:"created_at,timestamp(ms|utc|human)" json:"created_at"`

	orig *ps.ApprovalRequest
}

func (r *approvalRequest) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(r.orig, "", "  ")
}

func (r *approvalRequest) MarshalCSVValue() interface{} {
	return []*approvalRequest{r}
}

func toApprovalRequest(req *ps.ApprovalRequest) *approvalRequest {
	return &approvalRequest{
		ID:        req.ID,
		Action:    req.Action,
		Target:    req.Target.Name,
		Actor:     req.Actor.Name,
		ExpiresAt: printer.GetMilliseconds(req.ExpiresAt),
		CreatedAt: printer.GetMilliseconds(req.CreatedAt),
		orig:      req,
	}
}

func toApprovalRequests(requests []*ps.ApprovalRequest) []*approvalRequest {
	out := make([]*approvalRequest, 0, len(requests))
	for _, req := range requests {
		out = append(out, toApprovalRequest(req))
	}
	return out
}
