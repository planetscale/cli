package externalshard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
)

const resolvePageSize = 100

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

// resolveExternalShard finds an external shard by ID or name. The API only
// addresses external shards by ID, so the shard is looked up in the list rather
// than by putting user input into the request path.
func resolveExternalShard(ctx context.Context, client *ps.Client, org, database, branch, nameOrID string) (*ps.NekiExternalShard, error) {
	var byName *ps.NekiExternalShard
	for page := 1; ; page++ {
		shards, err := client.NekiExternalShards.List(ctx, &ps.ListNekiExternalShardsRequest{
			Organization: org,
			Database:     database,
			Branch:       branch,
			Page:         page,
			PerPage:      resolvePageSize,
		})
		if err != nil {
			return nil, handleError(err, database, branch, "")
		}
		for _, shard := range shards {
			if shard.ID == nameOrID {
				return shard, nil
			}
			if byName == nil && shard.Name == nameOrID {
				byName = shard
			}
		}
		if len(shards) < resolvePageSize {
			break
		}
	}

	if byName != nil {
		return byName, nil
	}
	return nil, handleError(&ps.Error{Code: ps.ErrNotFound}, database, branch, nameOrID)
}

// connectionFlags are the flags for one primary or replica Postgres connection.
type connectionFlags struct {
	role     string
	host     string
	port     int
	database string
	user     string
	password string
}

func (f *connectionFlags) flagNames() []string {
	names := []string{}
	for _, field := range []string{"host", "port", "database", "user", "password"} {
		names = append(names, f.role+"-"+field)
	}
	return names
}

func (f *connectionFlags) register(cmd *cobra.Command, label string) {
	cmd.Flags().StringVar(&f.host, f.role+"-host", "", fmt.Sprintf("Hostname or IP address of the %s", label))
	cmd.Flags().IntVar(&f.port, f.role+"-port", 0, fmt.Sprintf("Port of the %s (API default 5432)", label))
	cmd.Flags().StringVar(&f.database, f.role+"-database", "", fmt.Sprintf("Database name on the %s", label))
	cmd.Flags().StringVar(&f.user, f.role+"-user", "", fmt.Sprintf("Username for the %s", label))
	cmd.Flags().StringVar(&f.password, f.role+"-password", "", fmt.Sprintf(`Password for the %s, or "@-" to read it from stdin`, label))
}

func (f *connectionFlags) changed(cmd *cobra.Command) bool {
	for _, name := range f.flagNames() {
		if cmd.Flags().Changed(name) {
			return true
		}
	}
	return false
}

// connection returns the connection to send, or nil if none of its flags were set.
func (f *connectionFlags) connection(cmd *cobra.Command, stdin io.Reader) (*ps.NekiExternalShardConnection, error) {
	if !f.changed(cmd) {
		return nil, nil
	}

	password := f.password
	if password == "@-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("reading --%s-password from stdin: %w", f.role, err)
		}
		password = strings.TrimRight(string(data), "\r\n")
		if password == "" {
			return nil, fmt.Errorf("--%s-password read an empty password from stdin", f.role)
		}
	}

	return &ps.NekiExternalShardConnection{
		Host:     f.host,
		Port:     f.port,
		Database: f.database,
		User:     f.user,
		Password: password,
	}, nil
}

func validatePasswordStdin(primary, replica *connectionFlags) error {
	if primary.password == "@-" && replica.password == "@-" {
		return fmt.Errorf(`only one of --primary-password and --replica-password can read from stdin ("@-")`)
	}
	return nil
}
