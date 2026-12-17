package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func ListCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		page    int
		perPage int
	}

	cmd := &cobra.Command{
		Use:     "list <database> <branch>",
		Short:   "List external shards for a Neki database branch",
		Args:    cmdutil.ExactArgs("database", "branch"),
		Aliases: []string{"ls"},
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch := args[0], args[1]
			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching external shards for %s/%s", printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			shards, err := client.NekiExternalShards.List(cmd.Context(), &ps.ListNekiExternalShardsRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Page:         flags.page,
				PerPage:      flags.perPage,
			})
			if err != nil {
				return handleError(err, database, branch, "")
			}
			end()

			if len(shards) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No external shards found in %s/%s.\n", printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			return ch.Printer.PrintResource(toExternalShards(shards))
		},
	}

	cmd.Flags().IntVar(&flags.page, "page", 1, "Page number to fetch")
	cmd.Flags().IntVar(&flags.perPage, "per-page", resolvePageSize, "Number of results per page")

	return cmd
}
