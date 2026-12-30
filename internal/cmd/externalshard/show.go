package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func ShowCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <database> <branch> <external-shard-id>",
		Short:   "Show an external shard for a Neki database branch",
		Args:    cmdutil.ExactArgs("database", "branch", "external-shard-id"),
		Aliases: []string{"get"},
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, id := args[0], args[1], args[2]
			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching external shard %s", printer.BoldBlue(id)))
			defer end()

			shard, err := client.NekiExternalShards.Get(cmd.Context(), &ps.GetNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: id,
			})
			if err != nil {
				return handleError(err, database, branch, id)
			}
			end()

			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	return cmd
}
