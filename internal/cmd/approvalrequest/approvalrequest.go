package approvalrequest

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

type scope int

const (
	organizationScope scope = iota
	databaseScope
	keyspaceScope
)

func (s scope) argNames() []string {
	switch s {
	case databaseScope:
		return []string{"database"}
	case keyspaceScope:
		return []string{"database", "branch", "keyspace"}
	default:
		return nil
	}
}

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

	cmd.AddCommand(listCmd(ch, organizationScope))
	cmd.AddCommand(cancelCmd(ch, organizationScope))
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

	cmd.AddCommand(listCmd(ch, databaseScope))
	cmd.AddCommand(cancelCmd(ch, databaseScope))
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

	cmd.AddCommand(listCmd(ch, keyspaceScope))
	cmd.AddCommand(cancelCmd(ch, keyspaceScope))
	return cmd
}

func usage(verb string, names []string) string {
	use := verb
	for _, name := range names {
		use += " <" + name + ">"
	}
	return use
}

func listCmd(ch *cmdutil.Helper, s scope) *cobra.Command {
	var flags struct {
		page    int
		perPage int
	}

	names := s.argNames()
	cmd := &cobra.Command{
		Use:     usage("list", names),
		Short:   "List open approval requests",
		Aliases: []string{"ls"},
		Args:    cmdutil.ExactArgs(names...),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching approval requests for %s...", printer.BoldBlue(org)))
			defer end()

			requests, err := list(ctx, client, s, org, args, ps.WithPage(flags.page), ps.WithPerPage(flags.perPage))
			if err != nil {
				return notFound(ch, err, s, args, "")
			}
			end()

			if len(requests) == 0 && ch.Printer.Format() == printer.Human {
				if flags.page > 1 {
					ch.Printer.Printf("No open approval requests on page %d.\n", flags.page)
				} else {
					ch.Printer.Println("No open approval requests.")
				}
				return nil
			}

			return ch.Printer.PrintResource(toApprovalRequests(requests))
		},
	}

	cmd.Flags().IntVar(&flags.page, "page", 0, "Page number to fetch")
	cmd.Flags().IntVar(&flags.perPage, "per-page", 100, "Number of results per page")
	return cmd
}

func list(ctx context.Context, client *ps.Client, s scope, org string, args []string, opts ...ps.ListOption) ([]*ps.ApprovalRequest, error) {
	switch s {
	case databaseScope:
		return client.ApprovalRequests.ListDatabase(ctx, &ps.ListDatabaseApprovalRequestsRequest{
			Organization: org,
			Database:     args[0],
		}, opts...)
	case keyspaceScope:
		return client.ApprovalRequests.ListKeyspace(ctx, &ps.ListKeyspaceApprovalRequestsRequest{
			Organization: org,
			Database:     args[0],
			Branch:       args[1],
			Keyspace:     args[2],
		}, opts...)
	default:
		return client.ApprovalRequests.ListOrganization(ctx, &ps.ListOrganizationApprovalRequestsRequest{
			Organization: org,
		}, opts...)
	}
}

func cancelCmd(ch *cmdutil.Helper, s scope) *cobra.Command {
	var force bool

	names := append(s.argNames(), "id")
	cmd := &cobra.Command{
		Use:     usage("cancel", names),
		Short:   "Cancel an open approval request",
		Aliases: []string{"rm"},
		Args:    cmdutil.ExactArgs(names...),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization
			scopeArgs, id := args[:len(args)-1], args[len(args)-1]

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

			if err := cancel(ctx, client, s, org, scopeArgs, id); err != nil {
				return notFound(ch, err, s, scopeArgs, id)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Approval request %s was cancelled.\n", printer.BoldBlue(id))
				return nil
			}

			return ch.Printer.PrintResource(&cancelResult{Result: "approval request cancelled", ID: id})
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Cancel without confirmation")
	return cmd
}

func cancel(ctx context.Context, client *ps.Client, s scope, org string, args []string, id string) error {
	switch s {
	case databaseScope:
		return client.ApprovalRequests.CancelDatabase(ctx, &ps.CancelDatabaseApprovalRequestRequest{
			Organization: org,
			Database:     args[0],
			ID:           id,
		})
	case keyspaceScope:
		return client.ApprovalRequests.CancelKeyspace(ctx, &ps.CancelKeyspaceApprovalRequestRequest{
			Organization: org,
			Database:     args[0],
			Branch:       args[1],
			Keyspace:     args[2],
			ID:           id,
		})
	default:
		return client.ApprovalRequests.CancelOrganization(ctx, &ps.CancelOrganizationApprovalRequestRequest{
			Organization: org,
			ID:           id,
		})
	}
}

func notFound(ch *cmdutil.Helper, err error, s scope, args []string, id string) error {
	if cmdutil.ErrCode(err) != ps.ErrNotFound {
		return cmdutil.HandleError(err)
	}

	org := printer.BoldBlue(ch.Config.Organization)
	switch s {
	case databaseScope:
		if id != "" {
			return fmt.Errorf("approval request %s does not exist in database %s (organization: %s)", printer.BoldBlue(id), printer.BoldBlue(args[0]), org)
		}
		return fmt.Errorf("database %s does not exist in organization %s", printer.BoldBlue(args[0]), org)
	case keyspaceScope:
		if id != "" {
			return fmt.Errorf("approval request %s does not exist on %s/%s/%s (organization: %s)",
				printer.BoldBlue(id), printer.BoldBlue(args[0]), printer.BoldBlue(args[1]), printer.BoldBlue(args[2]), org)
		}
		return fmt.Errorf("keyspace %s does not exist on %s/%s, or approval requests are unavailable (organization: %s)",
			printer.BoldBlue(args[2]), printer.BoldBlue(args[0]), printer.BoldBlue(args[1]), org)
	default:
		if id != "" {
			return fmt.Errorf("approval request %s does not exist in organization %s", printer.BoldBlue(id), org)
		}
		return fmt.Errorf("organization %s does not exist, or approval requests are unavailable", org)
	}
}

type cancelResult struct {
	Result string `header:"result" json:"result"`
	ID     string `header:"id" json:"id"`
}

func (r *cancelResult) MarshalCSVValue() interface{} {
	return []*cancelResult{r}
}

type approvalRequest struct {
	ID        string `header:"id" json:"id"`
	Action    string `header:"action" json:"action"`
	Target    string `header:"target" json:"target"`
	Actor     string `header:"actor" json:"actor"`
	ExpiresAt int64  `header:"expires_at,timestamp(ms|utc|RFC3339)" json:"expires_at"`
	CreatedAt int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`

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
