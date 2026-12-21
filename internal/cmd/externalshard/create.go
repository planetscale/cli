package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

type connectionFlags struct {
	host     string
	port     int
	database string
	user     string
	password string
}

func (f *connectionFlags) register(cmd *cobra.Command, prefix, label string) {
	cmd.Flags().StringVar(&f.host, prefix+"-host", "", fmt.Sprintf("Hostname or IP address of the %s", label))
	cmd.Flags().IntVar(&f.port, prefix+"-port", 0, fmt.Sprintf("Port of the %s (default 5432)", label))
	cmd.Flags().StringVar(&f.database, prefix+"-database", "", fmt.Sprintf("Database name on the %s", label))
	cmd.Flags().StringVar(&f.user, prefix+"-user", "", fmt.Sprintf("Username for the %s", label))
	cmd.Flags().StringVar(&f.password, prefix+"-password", "", fmt.Sprintf("Password for the %s", label))
}

// connection returns nil when none of the connection's flags were set.
func (f *connectionFlags) connection() *ps.NekiExternalShardConnection {
	if *f == (connectionFlags{}) {
		return nil
	}
	return &ps.NekiExternalShardConnection{
		Host:     f.host,
		Port:     f.port,
		Database: f.database,
		User:     f.user,
		Password: f.password,
	}
}

func CreateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		readOnly         bool
		replicas         int
		clusterSize      string
		postgresBranch   string
		postgresDatabase string
		primary          connectionFlags
		replica          connectionFlags
	}

	cmd := &cobra.Command{
		Use:   "create <database> <branch> <name>",
		Short: "Create an external shard for a Neki database branch",
		Long: `Create an external shard for a Neki database branch.

Connect the external shard to a Postgres server with the --primary-* flags, and
optionally the --replica-* flags, or to a PlanetScale Postgres branch in the same
organization with --postgres-branch. With --postgres-branch, a role is created on
that branch for the external shard and deleted with it.`,
		Args: cmdutil.ExactArgs("database", "branch", "name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, name := args[0], args[1], args[2]
			client, err := ch.Client()
			if err != nil {
				return err
			}

			req := &ps.CreateNekiExternalShardRequest{
				Organization:     ch.Config.Organization,
				Database:         database,
				Branch:           branch,
				Name:             name,
				ClusterSize:      flags.clusterSize,
				PostgresBranch:   flags.postgresBranch,
				PostgresDatabase: flags.postgresDatabase,
				Primary:          flags.primary.connection(),
				Replica:          flags.replica.connection(),
			}
			if cmd.Flags().Changed("read-only") {
				req.ReadOnly = &flags.readOnly
			}
			if cmd.Flags().Changed("replicas") {
				req.Replicas = &flags.replicas
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Creating external shard %s in %s/%s", printer.BoldBlue(name), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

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
	cmd.Flags().IntVar(&flags.replicas, "replicas", 0, "Number of sidecar replicas (default 0)")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "External sidecar size SKU (default PS-10E)")
	cmd.Flags().StringVar(&flags.postgresBranch, "postgres-branch", "", "ID of a PlanetScale Postgres branch to connect to")
	cmd.Flags().StringVar(&flags.postgresDatabase, "postgres-database", "", "Database name on the Postgres branch (default postgres)")
	flags.primary.register(cmd, "primary", "primary Postgres server")
	flags.replica.register(cmd, "replica", "replica Postgres server")
	for _, prefix := range []string{"primary", "replica"} {
		for _, field := range []string{"host", "port", "database", "user", "password"} {
			cmd.MarkFlagsMutuallyExclusive("postgres-branch", prefix+"-"+field)
		}
	}
	cmd.MarkFlagsOneRequired("postgres-branch", "primary-host")

	return cmd
}
