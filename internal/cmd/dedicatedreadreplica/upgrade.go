package dedicatedreadreplica

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmd/branch"
	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// UpgradeCmd detaches a dedicated read replica into a standalone branch and
// upgrades that branch to a new Postgres major version.
func UpgradeCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		majorVersion string
		force        bool
	}

	cmd := &cobra.Command{
		Use:   "upgrade <database> <branch> <name> --major-version <version>",
		Short: "Upgrade a dedicated read replica to a new Postgres major version",
		Long: `Detach a dedicated read replica from its branch into a standalone branch
of the database, then upgrade the new branch to a new Postgres major version.

The new branch keeps the replica's name, region, cluster size, replica count,
storage configuration, and parameters, and receives a copy of the source
branch's roles. The dedicated read replica no longer exists once it is
detached. This cannot be undone.

The upgrade continues after this command returns. Until it finishes, the new
branch refuses backups, role creation, and new dedicated read replicas. Check
it with "pscale branch show".

This command is only available for PostgreSQL databases.`,
		Args: cmdutil.RequiredArgs("database", "branch", "name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, sourceBranch, name := args[0], args[1], args[2]

			client, err := ch.Client()
			if err != nil {
				return err
			}
			if err := cmdutil.RequirePostgresDatabase(ctx, client, ch.Config.Organization, database, "dedicated read replicas"); err != nil {
				return err
			}

			if !flags.force {
				confirmationName := fmt.Sprintf("%s/%s/%s", database, sourceBranch, name)
				if err := ch.Printer.ConfirmCommand(confirmationName, "upgrade dedicated read replica", "upgrade of dedicated read replica"); err != nil {
					return err
				}
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Upgrading dedicated read replica %s on %s/%s to Postgres %s", printer.BoldBlue(name), printer.BoldBlue(database), printer.BoldBlue(sourceBranch), printer.BoldBlue(flags.majorVersion)))
			defer end()

			upgraded, err := client.PostgresDedicatedReadReplicas.Upgrade(ctx, &ps.UpgradePostgresDedicatedReadReplicaRequest{
				Organization:         ch.Config.Organization,
				Database:             database,
				Branch:               sourceBranch,
				Replica:              name,
				PostgresMajorVersion: flags.majorVersion,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("dedicated read replica %s does not exist on %s/%s, or upgrades are not available for this branch (organization: %s)",
						printer.BoldBlue(name), printer.BoldBlue(database), printer.BoldBlue(sourceBranch), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Dedicated read replica %s was detached from %s/%s and is now branch %s, upgrading to Postgres %s.\n",
					printer.BoldBlue(name), printer.BoldBlue(database), printer.BoldBlue(sourceBranch), printer.BoldBlue(upgraded.Name), printer.BoldBlue(flags.majorVersion))
				ch.Printer.Printf("Check the upgrade with %s.\n",
					printer.BoldBlue(fmt.Sprintf("pscale branch show %s %s", database, upgraded.Name)))
				return nil
			}

			return ch.Printer.PrintResource(branch.ToPostgresBranch(upgraded))
		},
	}

	cmd.Flags().StringVar(&flags.majorVersion, "major-version", "", "The Postgres major version to upgrade to")
	cmd.Flags().BoolVar(&flags.force, "force", false, "Upgrade a dedicated read replica without confirmation")
	cmd.MarkFlagRequired("major-version") // nolint:errcheck
	return cmd
}
