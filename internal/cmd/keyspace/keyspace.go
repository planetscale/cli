package keyspace

import (
	"encoding/json"

	"github.com/planetscale/cli/internal/cmd/approvalrequest"
	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
)

// KeyspaceCmd handles the management of keyspaces within a database branch.
func KeyspaceCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "keyspace <command>",
		Short:             "List, show, and manage keyspaces",
		Long:              "List, show, and manage keyspaces.\n\nThis command is only supported for Vitess databases.",
		PersistentPreRunE: cmdutil.CheckAuthentication(ch.Config),
	}

	cmd.PersistentFlags().StringVar(&ch.Config.Organization, "org", ch.Config.Organization,
		"The organization for the current user")
	cmd.MarkPersistentFlagRequired("org") // nolint:errcheck

	cmd.AddCommand(ListCmd(ch))
	cmd.AddCommand(ShowCmd(ch))
	cmd.AddCommand(VSchemaCmd(ch))
	cmd.AddCommand(CreateCmd(ch))
	cmd.AddCommand(CreateExternalCmd(ch))
	cmd.AddCommand(DeleteCmd(ch))
	cmd.AddCommand(ResizeCmd(ch))
	cmd.AddCommand(ShardCmd(ch))
	cmd.AddCommand(RolloutStatusCmd(ch))
	cmd.AddCommand(ReadOnlyRegionsCmd(ch))
	cmd.AddCommand(UpdateSettingsCmd(ch))
	cmd.AddCommand(SettingsCmd(ch))
	cmd.AddCommand(ParametersCmd(ch))
	cmd.AddCommand(approvalrequest.KeyspaceCmd(ch))

	return cmd
}

type Keyspace struct {
	ID               string `json:"id"`
	Name             string `header:"name" json:"name"`
	Shards           int    `header:"shards" json:"shards"`
	Sharded          bool   `header:"sharded" json:"sharded"`
	Replicas         uint64 `header:"replicas" json:"replicas"`
	ExtraReplicas    uint64 `header:"extra_replicas" json:"extra_replicas"`
	ReadOnlyReplicas uint64 `header:"rdonly_replicas" json:"rdonly_replicas"`
	Resizing         bool   `header:"resizing" json:"resizing"`
	PendingResize    bool   `header:"pending_resize" json:"resize_pending"`

	ClusterSize string `header:"cluster_size" json:"cluster_name"`
	CreatedAt   int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`
	UpdatedAt   int64  `header:"updated_at,timestamp(ms|utc|RFC3339)" json:"updated_at"`

	orig *ps.Keyspace
}

type KeyspaceSettings struct {
	ReplicationDurabilityConstraintStrategy string            `header:"replication durability constraint strategy" json:"replication_durability_constraint"`
	VReplicationFlags                       VReplicationFlags `header:"inline" json:"vreplication_flags"`
	MaxRollout                              string            `header:"max rollout" json:"max_rollout"`
	Throttler                               Throttler         `header:"inline" json:"throttler"`
	Storage                                 Storage           `header:"inline" json:"storage"`
	RdonlyStorage                           RdonlyStorage     `header:"inline" json:"rdonly_storage"`

	orig *ps.Keyspace
}

func (k *KeyspaceSettings) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(k.orig, "", "  ")
}

func (k *KeyspaceSettings) MarshalCSVValue() interface{} {
	return []*KeyspaceSettings{k}
}

type VReplicationFlags struct {
	OptimizeInserts           bool `header:"optimize inserts" json:"optimize_inserts"`
	AllowNoBlobBinlogRowImage bool `header:"no blob binlog row image" json:"allow_no_blob_binlog_row_image"`
	VPlayerBatching           bool `header:"vplayer batching" json:"vplayer_batching"`
}

type Throttler struct {
	Enabled   bool   `header:"throttler enabled" json:"enabled"`
	Threshold string `header:"throttler threshold" json:"threshold"`
}

type Storage struct {
	DiskScalingStrategy string `header:"disk scaling strategy" json:"disk_scaling_strategy"`
	StorageBytes        string `header:"storage" json:"storage_bytes"`
	MaxStorageBytes     string `header:"max storage" json:"max_storage_bytes"`
	IOPS                string `header:"iops" json:"iops"`
	Throughput          string `header:"throughput" json:"throughput"`
}

type RdonlyStorage struct {
	IOPS       string `header:"rdonly iops" json:"rdonly_iops"`
	Throughput string `header:"rdonly throughput" json:"rdonly_throughput"`
}

func toKeyspaces(keyspaces []*ps.Keyspace) []*Keyspace {
	kss := make([]*Keyspace, 0, len(keyspaces))

	for _, k := range keyspaces {
		kss = append(kss, toKeyspace(k))
	}

	return kss
}

func toKeyspace(k *ps.Keyspace) *Keyspace {
	return &Keyspace{
		ID:               k.ID,
		Name:             k.Name,
		Shards:           k.Shards,
		Sharded:          k.Sharded,
		Replicas:         k.Replicas,
		ReadOnlyReplicas: k.ReadOnlyReplicas,
		Resizing:         k.Resizing,
		ClusterSize:      cmdutil.ToClusterSizeSlug(k.ClusterSize),
		CreatedAt:        cmdutil.TimeToMilliseconds(k.CreatedAt),
		UpdatedAt:        cmdutil.TimeToMilliseconds(k.UpdatedAt),
		orig:             k,
	}
}

func (k *Keyspace) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(k.orig, "", "  ")
}

func (k *Keyspace) MarshalCSVValue() interface{} {
	return []*Keyspace{k}
}
