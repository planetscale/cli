package keyspace

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

type KeyspaceResizeRequest struct {
	ID    string `json:"id"`
	State string `header:"state" json:"state"`

	ClusterSize        string `header:"cluster_size" json:"cluster_name"`
	PeviousClusterSize string `header:"previous_cluster_size" json:"previous_cluster_name"`

	PreviousReplicas uint `header:"previous_replicas" json:"previous_replicas"`
	Replicas         uint `header:"replicas" json:"replicas"`
	ExtraReplicas    uint `header:"extra_replicas" json:"extra_replicas"`

	ReadOnlyReplicas         string `header:"rdonly_replicas,n/a" json:"rdonly_replicas"`
	PreviousReadOnlyReplicas string `header:"previous_rdonly_replicas,n/a" json:"previous_rdonly_replicas"`

	CreatedAt   int64  `header:"created_at,timestamp(ms|utc|human)" json:"created_at"`
	StartedAt   *int64 `header:"started_at,timestamp(ms|utc|human)" json:"started_at"`
	CompletedAt *int64 `header:"completed_at,timestamp(ms|utc|human)" json:"completed_at"`

	orig *ps.KeyspaceResizeRequest
}

// ResizeCmd encapsulates the command for resizing a keyspace within a branch.
func ResizeCmd(ch *cmdutil.Helper) *cobra.Command {
	resizeReq := &ps.ResizeKeyspaceRequest{}

	var flags struct {
		additionalReplicas int
		clusterSize        string
		readOnlyReplicas   uint
	}

	cmd := &cobra.Command{
		Use:   "resize <database> <branch> <keyspace>",
		Short: "Resize a keyspace within a branch",
		Args:  cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch, keyspace := args[0], args[1], args[2]

			resizeReq.Organization = ch.Config.Organization
			resizeReq.Database = database
			resizeReq.Branch = branch
			resizeReq.Keyspace = keyspace

			if cmd.Flags().Changed("additional-replicas") {
				additionalReplicas := uint(flags.additionalReplicas)
				resizeReq.ExtraReplicas = &additionalReplicas
			}

			if cmd.Flags().Changed("cluster-size") {
				size := flags.clusterSize
				resizeReq.ClusterSize = &size
			}

			if cmd.Flags().Changed("rdonly-replicas") {
				readOnlyReplicas := flags.readOnlyReplicas
				resizeReq.ReadOnlyReplicas = &readOnlyReplicas
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Saving changes to keyspace %s in %s/%s", keyspace, database, branch))
			defer end()

			krr, err := client.Keyspaces.Resize(ctx, resizeReq)
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s, branch %s, or keyspace %s does not exist in organization %s", printer.BoldBlue(database), printer.BoldBlue(branch), printer.BoldBlue(keyspace), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Successfully saved changes to keyspace %s.\n", printer.BoldBlue(keyspace))
				return nil
			}

			return ch.Printer.PrintResource(toKeyspaceResizeRequest(krr))
		},
	}

	cmd.Flags().IntVar(&flags.additionalReplicas, "additional-replicas", 0, "number of additional replicas per shard. By default, each production cluster includes 2 replicas.")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "cluster size for the keyspace. Use `pscale size cluster list` to get a list of valid sizes.")

	cmd.Flags().UintVar(&flags.readOnlyReplicas, "rdonly-replicas", 0, "number of read-only replicas per shard in the primary region, for @rdonly traffic. Set to 0 to remove them. Adding them requires a production branch without read-only regions. Not available for external keyspaces.")

	cmd.RegisterFlagCompletionFunc("cluster-size", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return cmdutil.BranchClusterSizesCompletionFunc(ch, cmd, args, toComplete)
	})

	cmd.AddCommand(ResizeStatusCmd(ch))
	cmd.AddCommand(ResizeCancelCmd(ch))

	return cmd
}

func toKeyspaceResizeRequest(krr *ps.KeyspaceResizeRequest) *KeyspaceResizeRequest {
	return &KeyspaceResizeRequest{
		ID:                       krr.ID,
		State:                    krr.State,
		ClusterSize:              cmdutil.ToClusterSizeSlug(krr.ClusterSize),
		Replicas:                 krr.Replicas,
		ExtraReplicas:            krr.ExtraReplicas,
		ReadOnlyReplicas:         optionalCount(krr.ReadOnlyReplicas),
		PreviousReadOnlyReplicas: optionalCount(krr.PreviousReadOnlyReplicas),
		CreatedAt:                cmdutil.TimeToMilliseconds(krr.CreatedAt),
		StartedAt:                printer.GetMillisecondsIfExists(krr.StartedAt),
		CompletedAt:              printer.GetMillisecondsIfExists(krr.CompletedAt),
		orig:                     krr,
	}
}

// optionalCount keeps an unset count blank so it isn't mistaken for 0.
func optionalCount(n *uint) string {
	if n == nil {
		return ""
	}
	return strconv.FormatUint(uint64(*n), 10)
}

func (k *KeyspaceResizeRequest) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(k.orig, "", "  ")
}

func (k *KeyspaceResizeRequest) MarshalCSVValue() interface{} {
	return []*KeyspaceResizeRequest{k}
}
