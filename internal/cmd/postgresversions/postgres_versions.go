package postgresversions

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func OrgCmd(ch *cmdutil.Helper) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "postgres-versions",
		Short: "List available PostgreSQL versions for an organization",
		Long:  "List PostgreSQL versions available on the organization's default update channel for each engine.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			selectedEngine := ps.DatabaseEngine(engine)
			switch selectedEngine {
			case "", ps.DatabaseEnginePostgres, ps.DatabaseEngineNeki:
			default:
				return fmt.Errorf("invalid --engine %q, expected neki or postgresql", engine)
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}
			versions, err := client.PostgresVersions.ListForOrganization(cmd.Context(), &ps.ListOrganizationPostgresVersionsRequest{
				Organization: ch.Config.Organization,
				Engine:       selectedEngine,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}
			return printVersions(ch.Printer, versions)
		},
	}
	cmd.Flags().StringVar(&ch.Config.Organization, "org", ch.Config.Organization, "The organization for the current user")
	cmd.MarkFlagRequired("org") // nolint:errcheck
	cmd.Flags().StringVar(&engine, "engine", "", "Filter by engine (neki or postgresql). Defaults to both engines.")
	_ = cmd.RegisterFlagCompletionFunc("engine", cobra.FixedCompletions([]string{string(ps.DatabaseEngineNeki), string(ps.DatabaseEnginePostgres)}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func BranchCmd(ch *cmdutil.Helper) *cobra.Command {
	return &cobra.Command{
		Use:   "postgres-versions <database> <branch>",
		Short: "List available PostgreSQL versions for a branch",
		Long:  "List PostgreSQL versions available for an existing Postgres or Neki branch based on its update channel.",
		Args:  cmdutil.ExactArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := ch.Client()
			if err != nil {
				return err
			}
			versions, err := client.PostgresVersions.ListForBranch(cmd.Context(), &ps.ListBranchPostgresVersionsRequest{
				Organization: ch.Config.Organization,
				Database:     args[0],
				Branch:       args[1],
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}
			return printVersions(ch.Printer, versions)
		},
	}
}

type versionRow struct {
	Engine                 ps.DatabaseEngine `header:"engine" json:"engine"`
	Version                string            `header:"version" json:"version"`
	Default                bool              `header:"default" json:"default"`
	DefaultForMajorVersion bool              `header:"default for major" json:"default_for_major_version"`
	Preview                bool              `header:"preview" json:"preview"`
}

func printVersions(p *printer.Printer, versions []ps.PostgresVersion) error {
	if p.Format() == printer.JSON {
		return p.PrintJSON(versions)
	}
	if len(versions) == 0 && p.Format() == printer.Human {
		p.Println("No PostgreSQL versions available.")
		return nil
	}

	rows := make([]versionRow, 0, len(versions))
	for _, version := range versions {
		rows = append(rows, versionRow{
			Engine:                 version.Engine,
			Version:                version.Version,
			Default:                version.Default,
			DefaultForMajorVersion: version.DefaultForMajorVersion,
			Preview:                version.Preview,
		})
	}
	return p.PrintResource(rows)
}
