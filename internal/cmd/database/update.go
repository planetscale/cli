package database

import (
	"fmt"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// UpdateCmd updates configurable database settings.
func UpdateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		newName                           string
		defaultBranch                     string
		requireApprovalForDeploy          bool
		restrictBranchRegion              bool
		allowDataBranching                bool
		allowForeignKeyConstraints        bool
		automaticMigrations               bool
		migrationFramework                string
		migrationTableName                string
		insightsRawQueries                bool
		productionBranchWebConsole        bool
		multipleAdminsRequiredForDeletion bool
		defaultBranchTTL                  string
		applyToExisting                   bool
		confirm                           string
	}

	cmd := &cobra.Command{
		Use:   "update <database>",
		Short: "Update a database's settings",
		Long: `Update a database's settings.

Only flags you pass are sent to the API. Boolean flags must be set explicitly,
for example --insights-raw-queries=true or --insights-raw-queries=false.

Flags marked "Vitess only" are rejected for PostgreSQL databases.`,
		Args: cmdutil.RequiredArgs("database"),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return cmdutil.DatabaseCompletionFunc(ch, cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]

			req := &ps.UpdateDatabaseSettingsRequest{
				Organization: ch.Config.Organization,
				Database:     name,
			}

			changed := false
			vitessFlags := make([]string, 0, 7)

			if cmd.Flags().Changed("new-name") {
				req.NewName = &flags.newName
				changed = true
			}
			if cmd.Flags().Changed("default-branch") {
				req.DefaultBranch = &flags.defaultBranch
				changed = true
			}
			if cmd.Flags().Changed("restrict-branch-region") {
				req.RestrictBranchRegion = &flags.restrictBranchRegion
				changed = true
			}
			if cmd.Flags().Changed("production-branch-web-console") {
				req.ProductionBranchWebConsole = &flags.productionBranchWebConsole
				changed = true
			}
			if cmd.Flags().Changed("multiple-admins-required-for-deletion") {
				req.MultipleAdminsRequiredForDeletion = &flags.multipleAdminsRequiredForDeletion
				changed = true
			}

			if cmd.Flags().Changed("insights-raw-queries") {
				req.InsightsRawQueries = &flags.insightsRawQueries
				changed = true
				vitessFlags = append(vitessFlags, "--insights-raw-queries")
			}
			if cmd.Flags().Changed("require-approval-for-deploy") {
				req.RequireApprovalForDeploy = &flags.requireApprovalForDeploy
				changed = true
				vitessFlags = append(vitessFlags, "--require-approval-for-deploy")
			}
			if cmd.Flags().Changed("allow-data-branching") {
				req.AllowDataBranching = &flags.allowDataBranching
				changed = true
				vitessFlags = append(vitessFlags, "--allow-data-branching")
			}
			if cmd.Flags().Changed("allow-foreign-key-constraints") {
				req.AllowForeignKeyConstraints = &flags.allowForeignKeyConstraints
				changed = true
				vitessFlags = append(vitessFlags, "--allow-foreign-key-constraints")
			}
			if cmd.Flags().Changed("automatic-migrations") {
				req.AutomaticMigrations = &flags.automaticMigrations
				changed = true
				vitessFlags = append(vitessFlags, "--automatic-migrations")
			}
			if cmd.Flags().Changed("migration-framework") {
				req.MigrationFramework = &flags.migrationFramework
				changed = true
				vitessFlags = append(vitessFlags, "--migration-framework")
			}
			if cmd.Flags().Changed("migration-table-name") {
				req.MigrationTableName = &flags.migrationTableName
				changed = true
				vitessFlags = append(vitessFlags, "--migration-table-name")
			}

			if flags.applyToExisting && changed {
				return fmt.Errorf("--apply-to-existing-branches cannot be combined with other settings flags")
			}
			if cmd.Flags().Changed("confirm") {
				if !flags.applyToExisting {
					return fmt.Errorf("--confirm requires --apply-to-existing-branches")
				}
				if flags.confirm == "" {
					return fmt.Errorf("--confirm requires the confirmation ID from a preview")
				}
			}
			if cmd.Flags().Changed("default-branch-ttl") {
				ttl, err := cmdutil.ParseBranchTTL("default-branch-ttl", flags.defaultBranchTTL)
				if err != nil {
					return err
				}
				if flags.applyToExisting && ttl.Never {
					return fmt.Errorf(`--apply-to-existing-branches cannot be used with --default-branch-ttl "never"`)
				}
				req.DefaultBranchTTL = ttl
				changed = true
			}

			if !changed && !flags.applyToExisting {
				return fmt.Errorf("at least one settings flag must be provided")
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			if flags.applyToExisting {
				return applyBranchTTL(ctx, ch, client, req, flags.confirm)
			}

			if len(vitessFlags) > 0 {
				existing, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{
					Organization: ch.Config.Organization,
					Database:     name,
				})
				if err != nil {
					switch cmdutil.ErrCode(err) {
					case ps.ErrNotFound:
						return fmt.Errorf("database %s does not exist in organization %s",
							printer.BoldBlue(name), printer.BoldBlue(ch.Config.Organization))
					default:
						return cmdutil.HandleError(err)
					}
				}
				if existing.Kind != ps.DatabaseEngineMySQL {
					err := fmt.Sprintf("%s %s only valid for Vitess (MySQL) databases (database %s is %s)",
						strings.Join(vitessFlags, ", "),
						pluralFlags(len(vitessFlags)),
						printer.BoldBlue(name),
						printer.BoldBlue(string(existing.Kind)))
					if cmd.Flags().Changed("insights-raw-queries") {
						err += fmt.Sprintf("; for PostgreSQL, use 'pscale branch resize %s <branch> --parameters pgconf.pginsights.raw_queries=on|off'", name)
					}
					return fmt.Errorf("%s", err)
				}
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Updating database %s...", printer.BoldBlue(name)))
			defer end()

			database, err := client.Databases.UpdateSettings(ctx, req)
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s does not exist in organization %s",
						printer.BoldBlue(name), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			return printDatabase(ch, database)
		},
	}

	cmd.Flags().StringVar(&flags.newName, "new-name", "", "Rename the database (PostgreSQL and Vitess)")
	cmd.Flags().StringVar(&flags.defaultBranch, "default-branch", "", "The default branch of the database (PostgreSQL and Vitess)")
	cmd.Flags().BoolVar(&flags.restrictBranchRegion, "restrict-branch-region", false, "Limit branch creation to the database region (PostgreSQL and Vitess)")
	cmd.Flags().BoolVar(&flags.productionBranchWebConsole, "production-branch-web-console", false, "Allow the web console on the production branch (PostgreSQL and Vitess)")
	cmd.Flags().BoolVar(&flags.multipleAdminsRequiredForDeletion, "multiple-admins-required-for-deletion", false, "Require approval from two admins to delete the database (PostgreSQL and Vitess)")

	cmd.Flags().BoolVar(&flags.insightsRawQueries, "insights-raw-queries", false, "Collect full SQL queries for Insights (Vitess only; PostgreSQL uses pgconf.pginsights.raw_queries)")
	cmd.Flags().BoolVar(&flags.requireApprovalForDeploy, "require-approval-for-deploy", false, "Require admin approval for deploy requests (Vitess only)")
	cmd.Flags().BoolVar(&flags.allowDataBranching, "allow-data-branching", false, "Allow seeding branches with data (Vitess only)")
	cmd.Flags().BoolVar(&flags.allowForeignKeyConstraints, "allow-foreign-key-constraints", false, "Allow foreign key constraints (Vitess only)")
	cmd.Flags().BoolVar(&flags.automaticMigrations, "automatic-migrations", false, "Copy migration data to new branches and deploy requests (Vitess only)")
	cmd.Flags().StringVar(&flags.migrationFramework, "migration-framework", "", "Migration framework for the database (Vitess only)")
	cmd.Flags().StringVar(&flags.migrationTableName, "migration-table-name", "", "Migration table name for the database (Vitess only)")

	cmd.Flags().StringVar(&flags.defaultBranchTTL, "default-branch-ttl", "", `Default idle period after which new development branches are deleted, between 1h and 90d (for example 7d), or "never"`)
	cmd.Flags().BoolVar(&flags.applyToExisting, "apply-to-existing-branches", false, "Also apply the default branch TTL to existing development branches, after a preview and confirmation")
	cmd.Flags().StringVar(&flags.confirm, "confirm", "", "Confirm applying the default branch TTL to the previewed branches, using the confirmation ID from the preview")
	for _, name := range []string{"default-branch-ttl", "apply-to-existing-branches", "confirm"} {
		_ = cmd.Flags().MarkHidden(name)
	}

	return cmd
}

func pluralFlags(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}
