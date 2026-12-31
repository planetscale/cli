package keyspace

import (
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func ReadOnlyRegionsCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "read-only-regions <database> <branch> <keyspace>",
		Short: "List read-only regions for a keyspace",
		Long: "List read-only regions configured for a Vitess keyspace.\n\n" +
			"This command is only supported for Vitess databases.",
		Args: cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace := args[0], args[1], args[2]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching read-only regions for keyspace %s in %s/%s", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			k, err := client.Keyspaces.Get(cmd.Context(), &ps.GetKeyspaceRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
				Full:         true,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("keyspace %s does not exist in branch %s (database: %s, organization: %s)", printer.BoldBlue(keyspace), printer.BoldBlue(branch), printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if len(k.ReadOnlyRegions) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Println("No read-only regions have been configured for this keyspace.")
				return nil
			}

			return ch.Printer.PrintResource(toReadOnlyRegions(k.ReadOnlyRegions))
		},
	}

	cmd.AddCommand(
		ReadOnlyRegionsAddCmd(ch),
		ReadOnlyRegionsUpdateCmd(ch),
		ReadOnlyRegionsRemoveCmd(ch),
	)

	return cmd
}

type ReadOnlyRegion struct {
	Region      string `header:"region" json:"region"`
	ClusterSize string `header:"cluster_size" json:"cluster_name"`
	Replicas    int    `header:"replicas" json:"replicas"`
	IOPS        string `header:"iops" json:"iops"`
	Throughput  string `header:"throughput" json:"throughput"`

	orig *ps.ReadOnlyRegionKeyspace
}

func toReadOnlyRegions(regions []*ps.ReadOnlyRegionKeyspace) []*ReadOnlyRegion {
	out := make([]*ReadOnlyRegion, 0, len(regions))
	for _, region := range regions {
		r := &ReadOnlyRegion{
			Region:      region.Region,
			ClusterSize: region.ClusterDisplayName,
			Replicas:    region.Replicas,
			orig:        region,
		}
		if region.Storage != nil {
			r.IOPS, r.Throughput = storageIOCells(&region.Storage.KeyspaceStorageIO)
		}
		out = append(out, r)
	}
	return out
}

func (r *ReadOnlyRegion) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(r.orig, "", "  ")
}

func (r *ReadOnlyRegion) MarshalCSVValue() interface{} {
	return []*ReadOnlyRegion{r}
}

func readOnlyRegionConfigs(regions []*ps.ReadOnlyRegionKeyspace) []*ps.ReadOnlyRegionKeyspaceConfig {
	configs := make([]*ps.ReadOnlyRegionKeyspaceConfig, 0, len(regions))
	for _, region := range regions {
		clusterSize := region.ClusterName
		replicas := region.Replicas
		configs = append(configs, &ps.ReadOnlyRegionKeyspaceConfig{
			Region:      region.Region,
			ClusterSize: &clusterSize,
			Replicas:    &replicas,
		})
	}
	return configs
}

func readOnlyRegionIndex(regions []*ps.ReadOnlyRegionKeyspace, name string) int {
	for i, region := range regions {
		if region.Region == name {
			return i
		}
	}
	return -1
}

func getReadOnlyRegions(cmd *cobra.Command, ch *cmdutil.Helper, database, branch, keyspace string) (*ps.Client, []*ps.ReadOnlyRegionKeyspace, error) {
	client, err := ch.Client()
	if err != nil {
		return nil, nil, err
	}

	k, err := client.Keyspaces.Get(cmd.Context(), &ps.GetKeyspaceRequest{
		Organization: ch.Config.Organization,
		Database:     database,
		Branch:       branch,
		Keyspace:     keyspace,
		Full:         true,
	})
	if err != nil {
		switch cmdutil.ErrCode(err) {
		case ps.ErrNotFound:
			return nil, nil, fmt.Errorf("keyspace %s does not exist in branch %s (database: %s, organization: %s)", printer.BoldBlue(keyspace), printer.BoldBlue(branch), printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization))
		default:
			return nil, nil, cmdutil.HandleError(err)
		}
	}

	return client, k.ReadOnlyRegions, nil
}

func updateReadOnlyRegions(cmd *cobra.Command, ch *cmdutil.Helper, client *ps.Client, database, branch, keyspace string, configs []*ps.ReadOnlyRegionKeyspaceConfig) ([]*ps.ReadOnlyRegionKeyspace, error) {
	regions, err := client.Keyspaces.UpdateReadOnlyRegions(cmd.Context(), &ps.UpdateReadOnlyRegionsRequest{
		Organization:    ch.Config.Organization,
		Database:        database,
		Branch:          branch,
		Keyspace:        keyspace,
		ReadOnlyRegions: configs,
	})
	if err != nil {
		return nil, cmdutil.HandleError(err)
	}
	return regions, nil
}

func printReadOnlyRegionMutation(ch *cmdutil.Helper, message string, regions []*ps.ReadOnlyRegionKeyspace) error {
	if ch.Printer.Format() == printer.Human {
		ch.Printer.Println(message)
		return nil
	}
	return ch.Printer.PrintResource(toReadOnlyRegions(regions))
}
