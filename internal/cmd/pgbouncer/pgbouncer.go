package pgbouncer

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// Cmd manages dedicated PgBouncers for Postgres branches.
func Cmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pgbouncer <command>",
		Short: "Manage dedicated PgBouncers for a Postgres branch",
		Long: `Manage dedicated PgBouncers for a PostgreSQL database branch.

Dedicated PgBouncers run separately from the database nodes and provide
connection pooling for primary or replica traffic. This is distinct from the
local PgBouncer on port 6432 and from pgbouncer.* parameters on
'pscale branch resize'. The one exception is 'pscale pgbouncer restart', which
also accepts "primary" to restart the primary's local PgBouncer.

This command is only available for PostgreSQL databases.`,
		PersistentPreRunE: cmdutil.CheckAuthentication(ch.Config),
	}

	cmd.PersistentFlags().StringVar(&ch.Config.Organization, "org", ch.Config.Organization, "The organization for the current user")
	cmd.MarkPersistentFlagRequired("org") // nolint:errcheck

	cmd.AddCommand(ListCmd(ch))
	cmd.AddCommand(ShowCmd(ch))
	cmd.AddCommand(CreateCmd(ch))
	cmd.AddCommand(ResizeCmd(ch))
	cmd.AddCommand(DeleteCmd(ch))
	cmd.AddCommand(RestartCmd(ch))

	return cmd
}

// PgBouncer is the human/JSON/CSV view of a dedicated PgBouncer.
type PgBouncer struct {
	ID              string `header:"id" json:"id"`
	Name            string `header:"name" json:"name"`
	Target          string `header:"target" json:"target"`
	Size            string `header:"size" json:"size"`
	ReplicasPerCell int    `header:"replicas_per_cell" json:"replicas_per_cell"`
	ReplicasPerZone string `header:"replicas_per_zone" json:"replicas_per_zone"`
	Actor           string `header:"actor" json:"actor"`
	CreatedAt       int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`
	UpdatedAt       int64  `header:"updated_at,timestamp(ms|utc|RFC3339)" json:"updated_at"`

	orig *ps.PostgresBouncer
}

func (b *PgBouncer) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(b.orig, "", "  ")
}

func (b *PgBouncer) MarshalCSVValue() interface{} {
	return []*PgBouncer{b}
}

func toPgBouncer(bouncer *ps.PostgresBouncer) *PgBouncer {
	out := &PgBouncer{
		ID:              bouncer.ID,
		Name:            bouncer.Name,
		Target:          bouncer.Target,
		ReplicasPerCell: bouncer.ReplicasPerCell,
		ReplicasPerZone: formatReplicasPerZone(bouncer.ReplicasPerZone),
		Actor:           bouncer.Actor.Name,
		CreatedAt:       printer.GetMilliseconds(bouncer.CreatedAt),
		UpdatedAt:       printer.GetMilliseconds(bouncer.UpdatedAt),
		orig:            bouncer,
	}
	if bouncer.SKU != nil {
		if bouncer.SKU.DisplayName != "" {
			out.Size = bouncer.SKU.DisplayName
		} else {
			out.Size = bouncer.SKU.Name
		}
	} else if bouncer.BouncerSize != "" {
		out.Size = bouncer.BouncerSize
	} else {
		out.Size = "-"
	}
	if out.Actor == "" {
		out.Actor = "-"
	}
	return out
}

func toPgBouncers(bouncers []*ps.PostgresBouncer) []*PgBouncer {
	out := make([]*PgBouncer, 0, len(bouncers))
	for _, bouncer := range bouncers {
		out = append(out, toPgBouncer(bouncer))
	}
	return out
}

const replicasPerZoneFlagHelp = "Replica count for one availability zone as zone=count (e.g. us-west-2a=3). Repeatable. " +
	"Zones without a count use --replicas-per-cell."

func parseReplicasPerZone(values []string) (*[]ps.PostgresBouncerZoneReplicas, error) {
	if len(values) == 0 {
		return nil, nil
	}

	entries := make([]ps.PostgresBouncerZoneReplicas, 0, len(values))
	for _, value := range values {
		zone, count, found := strings.Cut(value, "=")
		if !found || zone == "" {
			return nil, fmt.Errorf("invalid --replicas-per-zone %q: expected zone=count (e.g. us-west-2a=3)", value)
		}
		replicas, err := strconv.Atoi(count)
		if err != nil {
			return nil, fmt.Errorf("invalid --replicas-per-zone %q: count must be an integer", value)
		}
		entries = append(entries, ps.PostgresBouncerZoneReplicas{Zone: zone, Replicas: replicas})
	}

	return &entries, nil
}

func formatReplicasPerZone(entries *[]ps.PostgresBouncerZoneReplicas) string {
	if entries == nil || len(*entries) == 0 {
		return "-"
	}

	parts := make([]string, 0, len(*entries))
	for _, entry := range *entries {
		parts = append(parts, fmt.Sprintf("%s=%d", entry.Zone, entry.Replicas))
	}
	return strings.Join(parts, ", ")
}
