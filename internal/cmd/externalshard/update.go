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
	}
	primary := &connectionFlags{role: "primary"}
	replica := &connectionFlags{role: "replica"}

	cmd := &cobra.Command{
		Use:   "update <database> <branch> <shard>",
		Short: "Update an external shard for a Neki database branch",
		Long: `Update an external shard for a Neki database branch.

<shard> is an external shard ID or name. Only the flags you pass are changed.
Changing the host, port, user, or database of a connection also requires its
password. Size and replica changes are applied asynchronously.`,
		Args: cmdutil.ExactArgs("database", "branch", "shard"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, nameOrID := args[0], args[1], args[2]

			if !cmd.Flags().Changed("replicas") && !cmd.Flags().Changed("cluster-size") && !flags.removeReplica &&
				!primary.changed(cmd) && !replica.changed(cmd) {
				return fmt.Errorf("at least one update flag is required")
			}
			if flags.removeReplica && replica.changed(cmd) {
				return fmt.Errorf("--remove-replica cannot be combined with --replica-* flags")
			}
			if err := validatePasswordStdin(primary, replica); err != nil {
				return err
			}

			primaryConnection, err := primary.connection(cmd, cmd.InOrStdin())
			if err != nil {
				return err
			}
			replicaConnection, err := replica.connection(cmd, cmd.InOrStdin())
			if err != nil {
				return err
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Updating external shard %s", printer.BoldBlue(nameOrID)))
			defer end()

			existing, err := resolveExternalShard(cmd.Context(), client, ch.Config.Organization, database, branch, nameOrID)
			if err != nil {
				return err
			}

			req := &ps.UpdateNekiExternalShardRequest{
				Organization:  ch.Config.Organization,
				Database:      database,
				Branch:        branch,
				ExternalShard: existing.ID,
				Primary:       primaryConnection,
				Replica:       replicaConnection,
				RemoveReplica: flags.removeReplica,
			}
			if cmd.Flags().Changed("replicas") {
				req.Replicas = &flags.replicas
			}
			if cmd.Flags().Changed("cluster-size") {
				size := cmdutil.ToSizeSKUName(flags.clusterSize)
				req.ClusterSize = &size
			}

			shard, err := client.NekiExternalShards.Update(cmd.Context(), req)
			if err != nil {
				return handleError(err, database, branch, nameOrID)
			}
			end()

			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	cmd.Flags().IntVar(&flags.replicas, "replicas", 0, "New number of sidecar replicas")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "New external sidecar size SKU, e.g. PS_20E_AWS_X86_NEKI")
	cmd.Flags().BoolVar(&flags.removeReplica, "remove-replica", false, "Remove the replica connection")
	primary.register(cmd, "primary Postgres server")
	replica.register(cmd, "replica Postgres server")

	return cmd
}
