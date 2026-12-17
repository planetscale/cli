package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func ShowCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <database> <branch> <shard>",
		Short:   "Show an external shard for a Neki database branch",
		Long:    "Show an external shard for a Neki database branch.\n\n<shard> is an external shard ID or name.",
		Args:    cmdutil.ExactArgs("database", "branch", "shard"),
		Aliases: []string{"get"},
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, nameOrID := args[0], args[1], args[2]
			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching external shard %s", printer.BoldBlue(nameOrID)))
			defer end()

			shard, err := resolveExternalShard(cmd.Context(), client, ch.Config.Organization, database, branch, nameOrID)
			if err != nil {
				return err
			}
			end()

			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	return cmd
}
