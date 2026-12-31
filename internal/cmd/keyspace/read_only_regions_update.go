package keyspace

import (
	"errors"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

func ReadOnlyRegionsUpdateCmd(ch *cmdutil.Helper) *cobra.Command {
	var clusterSize string
	var replicas int
	storageIO := storageIOFlags{name: "storage"}

	cmd := &cobra.Command{
		Use:   "update <database> <branch> <keyspace> <region>",
		Short: "Update a keyspace's read-only region",
		Long: "Update cluster size or replicas for a keyspace's read-only region.\n\n" +
			"<region> is a PlanetScale region slug already configured on the keyspace. List configured regions with: pscale keyspace read-only-regions <database> <branch> <keyspace>.",
		Args: cmdutil.RequiredArgs("database", "branch", "keyspace", "region"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace, region := args[0], args[1], args[2], args[3]

			sizeChanged := cmd.Flags().Changed("cluster-size") || cmd.Flags().Changed("replicas")
			if storageIO.changed(cmd) {
				// They are separate API requests, so one could be applied
				// without the other.
				if sizeChanged {
					return errors.New("--cluster-size and --replicas cannot be combined with IOPS and throughput flags, run a separate command for each")
				}
				return updateReadOnlyRegionStorageIO(cmd, ch, &storageIO, database, branch, keyspace, region)
			}

			if !sizeChanged {
				return fmt.Errorf("at least one of --cluster-size or --replicas is required")
			}
			if cmd.Flags().Changed("replicas") && replicas < 1 {
				return fmt.Errorf("--replicas must be greater than 0")
			}

			client, current, err := getReadOnlyRegions(cmd, ch, database, branch, keyspace)
			if err != nil {
				return err
			}
			index := readOnlyRegionIndex(current, region)
			if index < 0 {
				return fmt.Errorf("read-only region %s is not configured for keyspace %s", printer.BoldBlue(region), printer.BoldBlue(keyspace))
			}

			configs := readOnlyRegionConfigs(current)
			if cmd.Flags().Changed("cluster-size") {
				configs[index].ClusterSize = &clusterSize
			}
			if cmd.Flags().Changed("replicas") {
				configs[index].Replicas = &replicas
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Updating read-only region %s for keyspace %s", printer.BoldBlue(region), printer.BoldBlue(keyspace)))
			defer end()

			regions, err := updateReadOnlyRegions(cmd, ch, client, database, branch, keyspace, configs)
			if err != nil {
				return err
			}
			end()

			return printReadOnlyRegionMutation(ch, fmt.Sprintf("Updated read-only region %s for keyspace %s.", printer.BoldBlue(region), printer.BoldBlue(keyspace)), regions)
		},
	}

	cmd.Flags().StringVar(&clusterSize, "cluster-size", "", "cluster size for the keyspace in this read-only region. Use `pscale size cluster list` to get a list of valid sizes.")
	cmd.Flags().IntVar(&replicas, "replicas", 0, "number of replicas per shard in this read-only region")
	cmd.RegisterFlagCompletionFunc("cluster-size", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return cmdutil.BranchClusterSizesCompletionFunc(ch, cmd, args, toComplete)
	})
	storageIO.register(cmd, "disk in this read-only region", "the region's storage")

	return cmd
}

func updateReadOnlyRegionStorageIO(cmd *cobra.Command, ch *cmdutil.Helper, flags *storageIOFlags, database, branch, keyspace, region string) error {
	if err := flags.validate(cmd); err != nil {
		return err
	}

	client, err := ch.Client()
	if err != nil {
		return err
	}

	end := ch.Printer.PrintProgress(fmt.Sprintf("Updating read-only region %s for keyspace %s", printer.BoldBlue(region), printer.BoldBlue(keyspace)))
	defer end()

	req := &ps.UpdateReadOnlyRegionStorageRequest{
		Organization: ch.Config.Organization,
		Database:     database,
		Branch:       branch,
		Keyspace:     keyspace,
		Region:       region,
		Storage:      &ps.KeyspaceStorageUpdate{},
	}
	flags.apply(cmd, req.Storage)

	updated, err := client.Keyspaces.UpdateReadOnlyRegionStorage(cmd.Context(), req)
	if err != nil {
		switch cmdutil.ErrCode(err) {
		case ps.ErrNotFound:
			// The API gives the same answer for organizations without
			// configurable disk I/O.
			return fmt.Errorf("read-only region %s is not configured for keyspace %s in %s/%s (organization: %s), or configurable disk IOPS and throughput are not enabled", printer.BoldBlue(region), printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch), printer.BoldBlue(ch.Config.Organization))
		default:
			return cmdutil.HandleError(err)
		}
	}
	end()

	return printReadOnlyRegionMutation(ch, fmt.Sprintf("Updated read-only region %s for keyspace %s.", printer.BoldBlue(region), printer.BoldBlue(keyspace)), []*ps.ReadOnlyRegionKeyspace{updated})
}
