package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func UpdateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		replicas      int
		clusterSize   string
		removeReplica bool
		primary       connectionFlags
		replica       connectionFlags
	}

	cmd := &cobra.Command{
		Use:   "update <database> <branch> <external-shard-id>",
		Short: "Update an external shard for a Neki database branch",
		Long: `Update an external shard for a Neki database branch.

Only the flags you pass are changed. Changing the host, port, user, or database
of a connection also requires its password. Size and replica changes are applied
asynchronously.`,
		Args: cmdutil.ExactArgs("database", "branch", "external-shard-id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, id := args[0], args[1], args[2]

			req := &ps.UpdateNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: id,
				Primary:       flags.primary.connection(),
				Replica:       flags.replica.connection(),
				RemoveReplica: flags.removeReplica,
			}
			if cmd.Flags().Changed("replicas") {
				req.Replicas = &flags.replicas
			}
			if cmd.Flags().Changed("cluster-size") {
				req.ClusterSize = &flags.clusterSize
			}
			if req.Replicas == nil && req.ClusterSize == nil && req.Primary == nil && req.Replica == nil && !req.RemoveReplica {
				return fmt.Errorf("at least one update flag is required")
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Updating external shard %s", printer.BoldBlue(id)))
			defer end()

			shard, err := client.NekiExternalShards.Update(cmd.Context(), req)
			if err != nil {
				return handleError(err, database, branch, id)
			}
			end()

			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	cmd.Flags().IntVar(&flags.replicas, "replicas", 0, "New number of sidecar replicas")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "New external sidecar size")
	cmd.Flags().BoolVar(&flags.removeReplica, "remove-replica", false, "Remove the replica connection")
	flags.primary.register(cmd, "primary", "primary Postgres server")
	flags.replica.register(cmd, "replica", "replica Postgres server")
	for _, name := range []string{"replica-host", "replica-port", "replica-database", "replica-user", "replica-password"} {
		cmd.MarkFlagsMutuallyExclusive("remove-replica", name)
	}

	return cmd
}
