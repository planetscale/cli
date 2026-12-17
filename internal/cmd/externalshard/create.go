package externalshard

import (
	"context"
	"fmt"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func CreateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		readOnly       bool
		replicas       int
		clusterSize    string
		postgresBranch string
		postgresDBName string
	}
	primary := &connectionFlags{role: "primary"}
	replica := &connectionFlags{role: "replica"}

	cmd := &cobra.Command{
		Use:   "create <database> <branch> <name>",
		Short: "Create an external shard for a Neki database branch",
		Long: `Create an external shard for a Neki database branch.

Connect the shard either to a Postgres database with --primary-* flags (and
optionally --replica-* flags), or to a PlanetScale Postgres branch in the same
organization with --postgres-branch. With --postgres-branch, PlanetScale creates
a role on that branch for the external shard and deletes it with the shard.

Connections always use SSL.`,
		Example: `  pscale branch external-shard create mydb main legacy \
    --primary-host db.example.com --primary-database app \
    --primary-user neki --primary-password @- < password.txt

  pscale branch external-shard create mydb main legacy --postgres-branch pgdb/main`,
		Args: cmdutil.ExactArgs("database", "branch", "name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, name := args[0], args[1], args[2]

			if flags.postgresBranch != "" && (primary.changed(cmd) || replica.changed(cmd)) {
				return fmt.Errorf("--postgres-branch cannot be combined with --primary-* or --replica-* flags")
			}
			if flags.postgresBranch == "" && !primary.changed(cmd) {
				return fmt.Errorf("either --postgres-branch or the --primary-* connection flags are required")
			}
			if flags.postgresDBName != "" && flags.postgresBranch == "" {
				return fmt.Errorf("--postgres-dbname requires --postgres-branch")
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

			end := ch.Printer.PrintProgress(fmt.Sprintf("Creating external shard %s in %s/%s", printer.BoldBlue(name), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			req := &ps.CreateNekiExternalShardRequest{
				Organization:     ch.Config.Organization,
				Database:         database,
				Branch:           branch,
				Name:             name,
				PostgresDatabase: flags.postgresDBName,
				Primary:          primaryConnection,
				Replica:          replicaConnection,
			}
			if cmd.Flags().Changed("read-only") {
				req.ReadOnly = &flags.readOnly
			}
			if cmd.Flags().Changed("replicas") {
				req.Replicas = &flags.replicas
			}
			if flags.clusterSize != "" {
				req.ClusterSize = cmdutil.ToSizeSKUName(flags.clusterSize)
			}
			if flags.postgresBranch != "" {
				req.PostgresBranch, err = resolvePostgresBranchID(cmd.Context(), client, ch.Config.Organization, flags.postgresBranch)
				if err != nil {
					return err
				}
			}

			shard, err := client.NekiExternalShards.Create(cmd.Context(), req)
			if err != nil {
				return handleError(err, database, branch, "")
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("External shard %s was successfully created in %s/%s.\n", printer.BoldBlue(shard.Name), printer.BoldBlue(database), printer.BoldBlue(branch))
			}
			return ch.Printer.PrintResource(toExternalShard(shard))
		},
	}

	cmd.Flags().BoolVar(&flags.readOnly, "read-only", false, "Make the primary sidecar read-only")
	cmd.Flags().IntVar(&flags.replicas, "replicas", 0, "Number of sidecar replicas (API default 0)")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "External sidecar size SKU, e.g. PS_20E_AWS_X86_NEKI (default: PS_10E for the branch's cloud provider)")
	cmd.Flags().StringVar(&flags.postgresBranch, "postgres-branch", "", "PlanetScale Postgres branch to connect to, as <database>/<branch> or a branch ID")
	cmd.Flags().StringVar(&flags.postgresDBName, "postgres-dbname", "", "Database name on the Postgres branch (API default postgres)")
	primary.register(cmd, "primary Postgres server")
	replica.register(cmd, "replica Postgres server")

	return cmd
}

// resolvePostgresBranchID returns the ID for a Postgres branch given as
// <database>/<branch>. Any other value is treated as a branch ID.
func resolvePostgresBranchID(ctx context.Context, client *ps.Client, org, value string) (string, error) {
	database, branch, ok := strings.Cut(value, "/")
	if !ok {
		return value, nil
	}
	if database == "" || branch == "" || strings.Contains(branch, "/") {
		return "", fmt.Errorf("invalid --postgres-branch %q: expected <database>/<branch> or a branch ID", value)
	}

	b, err := client.DatabaseBranches.Get(ctx, &ps.GetDatabaseBranchRequest{
		Organization: org,
		Database:     database,
		Branch:       branch,
	})
	if err != nil {
		if cmdutil.ErrCode(err) == ps.ErrNotFound {
			return "", fmt.Errorf("branch %s does not exist in database %s", printer.BoldBlue(branch), printer.BoldBlue(database))
		}
		return "", cmdutil.HandleError(err)
	}
	return b.ID, nil
}
