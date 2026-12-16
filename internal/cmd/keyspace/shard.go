package keyspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// ShardCmd handles per-shard sizing and resize requests for a Vitess keyspace.
func ShardCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "shard <command>",
		Aliases: []string{"shards"},
		Short:   "List and resize individual shards in a keyspace",
		Long:    "List and resize individual shards in a Vitess keyspace.\n\nThis command is only supported for Vitess databases.",
	}

	cmd.AddCommand(ShardListCmd(ch))
	cmd.AddCommand(ShardEnableCmd(ch))
	cmd.AddCommand(ShardResizeCmd(ch))

	return cmd
}

// ShardListCmd lists shards and their per-shard cluster sizes for a keyspace.
func ShardListCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		page    int
		perPage int
	}

	cmd := &cobra.Command{
		Use:     "list <database> <branch> <keyspace>",
		Aliases: []string{"ls"},
		Short:   "List shards and their cluster sizes for a keyspace",
		Args:    cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace := args[0], args[1], args[2]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching shards for keyspace %s in %s/%s...", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			shards, err := client.Keyspaces.ListShards(cmd.Context(), &ps.ListKeyspaceShardsRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
				Page:         flags.page,
				PerPage:      flags.perPage,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return keyspaceNotFoundError(ch, database, branch, keyspace)
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if len(shards) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No shards with per-shard sizing found for keyspace %s in %s/%s.\n", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			return ch.Printer.PrintResource(toKeyspaceShards(shards))
		},
	}

	cmd.Flags().IntVar(&flags.page, "page", 0, "Page number to fetch")
	cmd.Flags().IntVar(&flags.perPage, "per-page", 25, "Number of results per page")

	return cmd
}

// ShardEnableCmd enables per-shard sizing for a sharded Vitess keyspace.
func ShardEnableCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "enable <database> <branch> <keyspace>",
		Short: "Enable per-shard sizing for a keyspace",
		Args:  cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace := args[0], args[1], args[2]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Enabling per-shard sizing for keyspace %s in %s/%s...", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			shards, err := client.Keyspaces.EnablePerShardSizing(cmd.Context(), &ps.EnableKeyspacePerShardSizingRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return keyspaceNotFoundError(ch, database, branch, keyspace)
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			return ch.Printer.PrintResource(toKeyspaceShards(shards))
		},
	}

	return cmd
}

// ShardResizeCmd resizes one or more shards in a Vitess keyspace.
func ShardResizeCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		shards      []string
		clusterSize string
		reset       bool
	}

	cmd := &cobra.Command{
		Use:   "resize <database> <branch> <keyspace>",
		Short: "Resize one or more shards within a keyspace",
		Args:  cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch, keyspace := args[0], args[1], args[2]

			keyRanges := normalizeKeyRanges(flags.shards)
			if len(keyRanges) == 0 {
				return errors.New("at least one --shard key range is required")
			}

			hasClusterSize := strings.TrimSpace(flags.clusterSize) != ""
			if !hasClusterSize && !flags.reset {
				return errors.New("either --cluster-size or --reset must be specified")
			}
			if hasClusterSize && flags.reset {
				return errors.New("--cluster-size and --reset cannot both be specified")
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Submitting shard resize for keyspace %s in %s/%s...", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			resizes := make([]*ps.KeyspaceShardResizeRequest, 0, len(keyRanges))
			for _, keyRange := range keyRanges {
				req := &ps.CreateKeyspaceShardResizeRequest{
					Organization: ch.Config.Organization,
					Database:     database,
					Branch:       branch,
					Keyspace:     keyspace,
					KeyRange:     keyRange,
					Reset:        flags.reset,
				}
				if hasClusterSize {
					size := strings.TrimSpace(flags.clusterSize)
					req.ClusterSize = &size
				}

				resize, err := client.Keyspaces.CreateShardResize(ctx, req)
				if err != nil {
					if len(resizes) == 0 {
						return cmdutil.HandleError(err)
					}
					created := make([]string, 0, len(resizes))
					for _, r := range resizes {
						created = append(created, fmt.Sprintf("%s (%s)", r.KeyRange, r.ID))
					}
					return fmt.Errorf("created shard resizes for %s before shard %s failed: %w", strings.Join(created, ", "), keyRange, cmdutil.HandleError(err))
				}
				resizes = append(resizes, resize)
			}
			end()

			if len(resizes) == 1 {
				return ch.Printer.PrintResource(toKeyspaceShardResizeRequest(resizes[0]))
			}
			return ch.Printer.PrintResource(toKeyspaceShardResizeRequests(resizes))
		},
	}

	cmd.Flags().StringSliceVar(&flags.shards, "shard", nil, "Shard key range to resize (e.g. -80). Repeatable or comma-separated.")
	cmd.Flags().StringVar(&flags.clusterSize, "cluster-size", "", "Cluster size for the shard. Use `pscale size cluster list` to get a list of valid sizes.")
	cmd.Flags().BoolVar(&flags.reset, "reset", false, "Reset the shard to inherit the keyspace cluster size.")

	cmd.RegisterFlagCompletionFunc("cluster-size", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return cmdutil.BranchClusterSizesCompletionFunc(ch, cmd, args, toComplete)
	})

	cmd.AddCommand(ShardResizeListCmd(ch))
	cmd.AddCommand(ShardResizeShowCmd(ch))
	cmd.AddCommand(ShardResizeCancelCmd(ch))

	return cmd
}

// ShardResizeListCmd lists shard resize requests for a keyspace.
func ShardResizeListCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		shard   string
		page    int
		perPage int
	}

	cmd := &cobra.Command{
		Use:     "list <database> <branch> <keyspace>",
		Aliases: []string{"ls", "status"},
		Short:   "List shard resize requests for a keyspace",
		Args:    cmdutil.RequiredArgs("database", "branch", "keyspace"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace := args[0], args[1], args[2]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching shard resize requests for keyspace %s in %s/%s...", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			resizes, err := client.Keyspaces.ListShardResizes(cmd.Context(), &ps.ListKeyspaceShardResizesRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
				KeyRange:     flags.shard,
				Page:         flags.page,
				PerPage:      flags.perPage,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}
			end()

			if len(resizes) == 0 && ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("No shard resize requests found for keyspace %s in %s/%s.\n", printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch))
				return nil
			}

			return ch.Printer.PrintResource(toKeyspaceShardResizeRequests(resizes))
		},
	}

	cmd.Flags().StringVar(&flags.shard, "shard", "", "Filter resize requests by shard key range")
	cmd.Flags().IntVar(&flags.page, "page", 0, "Page number to fetch")
	cmd.Flags().IntVar(&flags.perPage, "per-page", 25, "Number of results per page")

	return cmd
}

// ShardResizeShowCmd shows a single shard resize request by ID.
func ShardResizeShowCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <database> <branch> <keyspace> <resize-id>",
		Aliases: []string{"get"},
		Short:   "Show a shard resize request for a keyspace",
		Args:    cmdutil.RequiredArgs("database", "branch", "keyspace", "resize-id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace, resizeID := args[0], args[1], args[2], args[3]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching shard resize %s for keyspace %s in %s/%s...", printer.BoldBlue(resizeID), printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			resize, err := client.Keyspaces.GetShardResize(cmd.Context(), &ps.GetKeyspaceShardResizeRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
				ID:           resizeID,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}
			end()

			return ch.Printer.PrintResource(toKeyspaceShardResizeRequest(resize))
		},
	}

	return cmd
}

// ShardResizeCancelCmd cancels an active shard resize request by ID.
func ShardResizeCancelCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel <database> <branch> <keyspace> <resize-id>",
		Short: "Cancel an active shard resize request for a keyspace",
		Args:  cmdutil.RequiredArgs("database", "branch", "keyspace", "resize-id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			database, branch, keyspace, resizeID := args[0], args[1], args[2], args[3]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Canceling shard resize %s for keyspace %s in %s/%s...", printer.BoldBlue(resizeID), printer.BoldBlue(keyspace), printer.BoldBlue(database), printer.BoldBlue(branch)))
			defer end()

			resize, err := client.Keyspaces.CancelShardResize(cmd.Context(), &ps.CancelKeyspaceShardResizeRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
				Keyspace:     keyspace,
				ID:           resizeID,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}
			end()

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Canceled shard resize %s for keyspace %s.\n", printer.BoldBlue(resizeID), printer.BoldBlue(keyspace))
				return nil
			}

			return ch.Printer.PrintResource(toKeyspaceShardResizeRequest(resize))
		},
	}

	return cmd
}

type KeyspaceShard struct {
	KeyRange             string `header:"key_range" json:"key_range"`
	EffectiveClusterSize string `header:"cluster_size" json:"effective_cluster_size"`
	OverrideClusterSize  string `header:"override_cluster_size,n/a" json:"override_cluster_size"`
	HasOverride          bool   `header:"has_override" json:"has_override"`
	ActiveResize         bool   `header:"active_resize" json:"active_resize"`
	CreatedAt            int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`
	UpdatedAt            int64  `header:"updated_at,timestamp(ms|utc|RFC3339)" json:"updated_at"`

	orig *ps.KeyspaceShard
}

func toKeyspaceShards(shards []*ps.KeyspaceShard) []*KeyspaceShard {
	out := make([]*KeyspaceShard, 0, len(shards))
	for _, s := range shards {
		out = append(out, toKeyspaceShard(s))
	}
	return out
}

func toKeyspaceShard(s *ps.KeyspaceShard) *KeyspaceShard {
	effectiveSize := s.EffectiveClusterDisplayName
	if effectiveSize == "" {
		effectiveSize = cmdutil.ToClusterSizeSlug(s.EffectiveClusterSize)
	}

	overrideSize := ""
	if s.OverrideClusterSize != nil && *s.OverrideClusterSize != "" {
		overrideSize = cmdutil.ToClusterSizeSlug(*s.OverrideClusterSize)
	}

	return &KeyspaceShard{
		KeyRange:             s.KeyRange,
		EffectiveClusterSize: effectiveSize,
		OverrideClusterSize:  overrideSize,
		HasOverride:          s.HasOverride,
		ActiveResize:         s.ActiveResize,
		CreatedAt:            cmdutil.TimeToMilliseconds(s.CreatedAt),
		UpdatedAt:            cmdutil.TimeToMilliseconds(s.UpdatedAt),
		orig:                 s,
	}
}

func (s *KeyspaceShard) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(s.orig, "", "  ")
}

func (s *KeyspaceShard) MarshalCSVValue() interface{} {
	return []*KeyspaceShard{s}
}

type KeyspaceShardResizeRequest struct {
	ID                  string `header:"id" json:"id"`
	KeyRange            string `header:"key_range" json:"key_range"`
	State               string `header:"state" json:"state"`
	ClusterSize         string `header:"cluster_size,n/a" json:"cluster_name"`
	PreviousClusterSize string `header:"previous_cluster_size,n/a" json:"previous_cluster_name"`
	Reset               bool   `header:"reset" json:"reset"`
	CreatedAt           int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`
	StartedAt           *int64 `header:"started_at,timestamp(ms|utc|RFC3339)" json:"started_at"`
	CompletedAt         *int64 `header:"completed_at,timestamp(ms|utc|RFC3339)" json:"completed_at"`

	orig *ps.KeyspaceShardResizeRequest
}

func toKeyspaceShardResizeRequests(resizes []*ps.KeyspaceShardResizeRequest) []*KeyspaceShardResizeRequest {
	out := make([]*KeyspaceShardResizeRequest, 0, len(resizes))
	for _, r := range resizes {
		out = append(out, toKeyspaceShardResizeRequest(r))
	}
	return out
}

func toKeyspaceShardResizeRequest(r *ps.KeyspaceShardResizeRequest) *KeyspaceShardResizeRequest {
	return &KeyspaceShardResizeRequest{
		ID:                  r.ID,
		KeyRange:            r.KeyRange,
		State:               r.State,
		ClusterSize:         optionalClusterSize(r.ClusterDisplayName, r.ClusterSize),
		PreviousClusterSize: optionalClusterSize(r.PreviousClusterDisplayName, r.PreviousClusterSize),
		Reset:               r.Reset,
		CreatedAt:           cmdutil.TimeToMilliseconds(r.CreatedAt),
		StartedAt:           printer.GetMillisecondsIfExists(r.StartedAt),
		CompletedAt:         printer.GetMillisecondsIfExists(r.CompletedAt),
		orig:                r,
	}
}

func (k *KeyspaceShardResizeRequest) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(k.orig, "", "  ")
}

func (k *KeyspaceShardResizeRequest) MarshalCSVValue() interface{} {
	return []*KeyspaceShardResizeRequest{k}
}

func optionalClusterSize(displayName, sku *string) string {
	if displayName != nil && *displayName != "" {
		return *displayName
	}
	if sku != nil && *sku != "" {
		return cmdutil.ToClusterSizeSlug(*sku)
	}
	return ""
}

func normalizeKeyRanges(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		kr := strings.TrimSpace(item)
		if kr == "" {
			continue
		}
		if _, ok := seen[kr]; ok {
			continue
		}
		seen[kr] = struct{}{}
		out = append(out, kr)
	}
	return out
}
