package externalshard

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
)

const resolvePageSize = 100

func ExternalShardCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "external-shard <command>",
		Aliases: []string{"ext-shard"},
		Short:   "Manage external shards for a Neki database branch",
		Long:    "Manage external shards for a Neki database branch.\n\nThis command is only supported for Neki databases.",
	}

	cmd.AddCommand(
		ListCmd(ch),
		ShowCmd(ch),
	)

	return cmd
}

type externalShardDisplay struct {
	ID        string `header:"id" json:"id"`
	Name      string `header:"name" json:"name"`
	Size      string `header:"size" json:"size"`
	Replicas  int    `header:"replicas" json:"replicas"`
	ReadOnly  bool   `header:"read only" json:"read_only"`
	Ready     bool   `header:"ready" json:"ready"`
	Primary   string `header:"primary" json:"primary"`
	Replica   string `header:"replica" json:"replica"`
	CreatedAt string `header:"created at" json:"created_at"`

	orig *ps.NekiExternalShard
}

func (e *externalShardDisplay) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.orig)
}

func (e *externalShardDisplay) MarshalCSVValue() interface{} {
	return []*externalShardDisplay{e}
}

func toExternalShard(shard *ps.NekiExternalShard) *externalShardDisplay {
	size := shard.ClusterName
	if shard.ClusterDisplayName != "" {
		size = shard.ClusterDisplayName
	}

	return &externalShardDisplay{
		ID:        shard.ID,
		Name:      shard.Name,
		Size:      size,
		Replicas:  shard.Replicas,
		ReadOnly:  shard.ReadOnly,
		Ready:     shard.Ready,
		Primary:   formatConnection(shard.Primary),
		Replica:   formatConnection(shard.Replica),
		CreatedAt: shard.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
		orig:      shard,
	}
}

func toExternalShards(shards []*ps.NekiExternalShard) []*externalShardDisplay {
	out := make([]*externalShardDisplay, 0, len(shards))
	for _, shard := range shards {
		out = append(out, toExternalShard(shard))
	}
	return out
}

func formatConnection(dsn *ps.NekiExternalShardDataSourceName) string {
	if dsn == nil || dsn.Host == "" {
		return "-"
	}
	if dsn.Port > 0 && dsn.Database != "" {
		return fmt.Sprintf("%s:%d/%s", dsn.Host, dsn.Port, dsn.Database)
	}
	if dsn.Database != "" {
		return fmt.Sprintf("%s/%s", dsn.Host, dsn.Database)
	}
	return dsn.Host
}

// resolveExternalShardID resolves an external shard name or ID to its ID.
func resolveExternalShardID(ctx context.Context, client *ps.Client, org, database, branch, nameOrID string) (string, error) {
	for page := 1; ; page++ {
		shards, err := client.NekiExternalShards.List(ctx, &ps.ListNekiExternalShardsRequest{
			Organization: org,
			Database:     database,
			Branch:       branch,
			Page:         page,
			PerPage:      resolvePageSize,
		})
		if err != nil {
			return "", handleError(err, database, branch, "")
		}
		for _, shard := range shards {
			if shard.ID == nameOrID || shard.Name == nameOrID {
				return shard.ID, nil
			}
		}
		if len(shards) < resolvePageSize {
			break
		}
	}

	return "", handleError(&ps.Error{Code: ps.ErrNotFound}, database, branch, nameOrID)
}
