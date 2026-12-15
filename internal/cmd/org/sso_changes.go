package org

import (
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func SSOChangesCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		userID           string
		kind             string
		excludeNoChanges bool
		startingAfter    string
		endingBefore     string
		limit            int
	}

	cmd := &cobra.Command{
		Use:     "changes",
		Short:   "List SSO role and team changes",
		Aliases: []string{"ls"},
		Long: `List the role and team changes SSO sign-in and directory sync made in the last 90 days, newest first.

Changes include member emails and IdP groups, so tokens need both SSO management
and member read access. A signed-in member can always list their own changes by
passing their own --user-id.`,
		Example: `  pscale org sso changes --org example
  pscale org sso changes --org example --kind role --exclude-no-changes
  pscale org sso changes --org example --user-id user_123`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization

			if flags.kind != "" && flags.kind != "role" && flags.kind != "team" {
				return fmt.Errorf("--kind must be role or team")
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching SSO changes for %s...", printer.BoldBlue(org)))
			defer end()

			changes, err := client.OrganizationSSO.ListChanges(ctx, &ps.ListOrganizationSSOChangesRequest{
				Organization:     org,
				UserID:           flags.userID,
				Kind:             flags.kind,
				ExcludeNoChanges: flags.excludeNoChanges,
			}, ps.WithStartingAfter(flags.startingAfter), ps.WithEndingBefore(flags.endingBefore), ps.WithLimit(flags.limit))
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("organization %s does not exist, or SSO changes are unavailable", printer.BoldBlue(org))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if len(changes) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No SSO changes in %s.\n", printer.BoldBlue(org))
				return nil
			}

			return ch.Printer.PrintResource(toSSOChanges(changes))
		},
	}

	cmd.Flags().StringVar(&flags.userID, "user-id", "", "Only changes for this user ID")
	cmd.Flags().StringVar(&flags.kind, "kind", "", "Only role changes or only team changes (role, team)")
	cmd.Flags().BoolVar(&flags.excludeNoChanges, "exclude-no-changes", false, "Leave out syncs that changed nothing")
	cmd.Flags().StringVar(&flags.startingAfter, "starting-after", "", "Public ID to start after (for pagination)")
	cmd.Flags().StringVar(&flags.endingBefore, "ending-before", "", "Public ID to end before (for pagination)")
	cmd.Flags().IntVar(&flags.limit, "limit", 0, "Number of results to return (max 100)")
	return cmd
}

type ssoChange struct {
	ID            string `header:"id" json:"id"`
	Kind          string `header:"kind" json:"kind"`
	Source        string `header:"source" json:"source"`
	Outcome       string `header:"outcome" json:"outcome"`
	User          string `header:"user" json:"user"`
	Team          string `header:"team" json:"team"`
	PreviousRole  string `header:"previous_role" json:"previous_role"`
	ResultingRole string `header:"resulting_role" json:"resulting_role"`
	NoChanges     bool   `header:"no_changes" json:"no_changes"`
	CreatedAt     int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`

	orig *ps.SSOChange
}

func (c *ssoChange) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(c.orig, "", "  ")
}

func (c *ssoChange) MarshalCSVValue() interface{} {
	return []*ssoChange{c}
}

func ssoChangeString(v *string) string {
	if v == nil || *v == "" {
		return "-"
	}
	return *v
}

func ssoChangeTeam(team *ps.SSOChangeTeam) string {
	if team == nil || team.Name == "" {
		return "-"
	}
	return team.Name
}

func toSSOChange(change *ps.SSOChange) *ssoChange {
	user := change.User.Email
	if user == "" {
		user = change.User.DisplayName
	}
	return &ssoChange{
		ID:            change.ID,
		Kind:          change.Kind,
		Source:        change.Source,
		Outcome:       change.Outcome,
		User:          user,
		Team:          ssoChangeTeam(change.Team),
		PreviousRole:  ssoChangeString(change.PreviousRole),
		ResultingRole: ssoChangeString(change.ResultingRole),
		NoChanges:     change.NoChanges,
		CreatedAt:     printer.GetMilliseconds(change.CreatedAt),
		orig:          change,
	}
}

func toSSOChanges(changes []*ps.SSOChange) []*ssoChange {
	out := make([]*ssoChange, 0, len(changes))
	for _, change := range changes {
		out = append(out, toSSOChange(change))
	}
	return out
}
