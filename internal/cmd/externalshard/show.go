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
		Use:     "show <database> <branch> <shard>",
		Short:   "Show an external shard for a Neki database branch",
		Long:    "Show an external shard for a Neki database branch.\n\n<shard> may be an external shard ID or name.",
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

			shard, err := client.NekiExternalShards.Get(cmd.Context(), &ps.GetNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: nameOrID,
			})
			if err != nil {
				if cmdutil.ErrCode(err) != ps.ErrNotFound {
					return handleError(err, database, branch, nameOrID)
				}
				id, resolveErr := resolveExternalShardID(cmd.Context(), client, ch.Config.Organization, database, branch, nameOrID)
				if resolveErr != nil {
					return resolveErr
				}
				shard, err = client.NekiExternalShards.Get(cmd.Context(), &ps.GetNekiExternalShardRequest{
					Organization:  ch.Config.Organization,
					Database:      database,
					Branch:        branch,
					ExternalShard: id,
				})
				if err != nil {
					return handleError(err, database, branch, nameOrID)
				}
			}
			end()

			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	return cmd
}
