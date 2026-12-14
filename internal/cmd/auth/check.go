package auth

import (
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"

	"github.com/spf13/cobra"
)

func CheckCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Args:  cobra.NoArgs,
		Short: "Check if you are authenticated",
		RunE: func(cmd *cobra.Command, args []string) error {
			explicitToken := ch.Config.AccessToken != ""
			if err := ch.Config.LoadAccessToken(); err != nil {
				return err
			}
			ctx := cmd.Context()
			resp := buildAuthCheckResponse(ctx, ch, !explicitToken)
			return renderAuthCheck(ch, resp)
		},
	}

	return cmd
}

func renderAuthCheck(ch *cmdutil.Helper, resp AuthCheckResponse) error {
	if ch.Printer.Format() == printer.JSON {
		if err := ch.Printer.PrintJSON(resp); err != nil {
			return err
		}
		return authCheckExitCode(resp)
	}

	if !resp.Authenticated {
		msg := "You are not authenticated."
		if len(resp.Issues) > 0 {
			msg = resp.Issues[0].Message
		}
		return &cmdutil.Error{
			Msg:      msg,
			ExitCode: cmdutil.ActionRequestedExitCode,
		}
	}

	ch.Printer.Println("You are authenticated.")
	if resp.Organization != "" {
		ch.Printer.Printf("Organization: %s\n", resp.Organization)
	}
	for _, warning := range resp.Warnings {
		ch.Printer.Printf("Warning: %s\n", warning)
	}
	for _, issue := range resp.Issues {
		ch.Printer.Printf("Note: %s — %s\n", issue.Message, issue.Remediation)
	}
	return nil
}
