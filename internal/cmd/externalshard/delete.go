package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func DeleteCmd(ch *cmdutil.Helper) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "delete <database> <branch> <shard>",
		Short:   "Delete an external shard from a Neki database branch",
		Long:    "Delete an external shard from a Neki database branch.\n\n<shard> is an external shard ID or name. The external Postgres database is not changed. If the external shard was created from a PlanetScale Postgres branch, the role created for it is deleted.",
		Args:    cmdutil.ExactArgs("database", "branch", "shard"),
		Aliases: []string{"rm"},
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, nameOrID := args[0], args[1], args[2]
			if !force {
				confirmationName := fmt.Sprintf("%s/%s/%s", database, branch, nameOrID)
				if err := ch.Printer.ConfirmCommand(confirmationName, "delete external shard", "deletion of external shard"); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Deleting external shard %s from %s/%s", printer.BoldBlue(nameOrID), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			shard, err := resolveExternalShard(cmd.Context(), client, ch.Config.Organization, database, branch, nameOrID)
			if err != nil {
				return err
			}

			err = client.NekiExternalShards.Delete(cmd.Context(), &ps.DeleteNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: shard.ID,
			})
			if err != nil {
				return handleError(err, database, branch, nameOrID)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("External shard %s was successfully deleted from %s/%s.\n", printer.BoldBlue(shard.Name), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			return ch.Printer.PrintResource(map[string]string{
				"result":            "external shard deleted",
				"external_shard_id": shard.ID,
				"name":              shard.Name,
				"branch":            branch,
			})
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Delete the external shard without confirmation")
	return cmd
}
