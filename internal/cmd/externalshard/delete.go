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
		Use:   "delete <database> <branch> <external-shard-id>",
		Short: "Delete an external shard from a Neki database branch",
		Long: `Delete an external shard from a Neki database branch.

The external Postgres database is not changed. If the external shard is connected
to a PlanetScale Postgres branch, the role created for it on that branch is deleted.`,
		Args:    cmdutil.ExactArgs("database", "branch", "external-shard-id"),
		Aliases: []string{"rm"},
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, id := args[0], args[1], args[2]
			if !force {
				confirmationName := fmt.Sprintf("%s/%s/%s", database, branch, id)
				if err := ch.Printer.ConfirmCommand(confirmationName, "delete external shard", "deletion of external shard"); err != nil {
					return err
				}
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Deleting external shard %s from %s/%s", printer.BoldBlue(id), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			err = client.NekiExternalShards.Delete(cmd.Context(), &ps.DeleteNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: id,
			})
			if err != nil {
				return handleError(err, database, branch, id)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("External shard %s was successfully deleted from %s/%s.\n", printer.BoldBlue(id), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			return ch.Printer.PrintResource(map[string]string{
				"result":            "external shard deleted",
				"external_shard_id": id,
				"branch":            branch,
			})
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Delete the external shard without confirmation")
	return cmd
}
