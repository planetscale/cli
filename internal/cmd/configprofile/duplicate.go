package configprofile

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func DuplicateCmd(ch *cmdutil.Helper) *cobra.Command {
	return &cobra.Command{
		Use:   "duplicate <database> <branch> <profile> <new-name>",
		Short: "Duplicate a Neki configuration profile on the same branch",
		Long:  "Create a configuration profile on the same branch using the source profile's settings and customized parameters. Parameters at their defaults use the current defaults.",
		Args:  cmdutil.ExactArgs("database", "branch", "profile", "new-name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, source, name := args[0], args[1], args[2], args[3]
			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Duplicating configuration profile %s", printer.BoldBlue(source)))
			defer end()
			profile, err := client.NekiShardConfigurationProfiles.Duplicate(cmd.Context(), &ps.DuplicateNekiShardConfigurationProfileRequest{
				Organization:         ch.Config.Organization,
				Database:             database,
				Branch:               branch,
				ConfigurationProfile: source,
				Name:                 name,
			})
			if err != nil {
				return handleError(err, database, branch, source)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Duplicated configuration profile %s as %s.\n", printer.BoldBlue(source), printer.BoldBlue(profile.Name))
			}
			return ch.Printer.PrintResource(toProfile(profile))
		},
	}
}
