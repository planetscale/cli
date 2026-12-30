package externalshard

import (
	"encoding/json"
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
)

func ExternalShardCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "external-shard <command>",
		Short: "Manage external shards for a Neki database branch",
		Long:  "Manage external shards for a Neki database branch.\n\nAn external shard connects a Postgres database outside the Neki cluster to the branch through a sidecar.\n\nThis command is only supported for Neki databases.",
	}

	cmd.AddCommand(
		CreateCmd(ch),
		DeleteCmd(ch),
		ListCmd(ch),
		ShowCmd(ch),
		UpdateCmd(ch),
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
	size := shard.ClusterDisplayName
	if size == "" {
		size = shard.ClusterName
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

// formatConnection renders a connection as user@host:port/database.
func formatConnection(dsn *ps.NekiExternalShardDataSourceName) string {
	if dsn == nil || dsn.Host == "" {
		return "-"
	}
	out := dsn.Host
	if dsn.User != "" {
		out = dsn.User + "@" + out
	}
	if dsn.Port > 0 {
		out = fmt.Sprintf("%s:%d", out, dsn.Port)
	}
	if dsn.Database != "" {
		out += "/" + dsn.Database
	}
	return out
}
