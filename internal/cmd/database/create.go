package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"

	ps "github.com/planetscale/cli/internal/planetscale"

	"github.com/spf13/cobra"
)

// CreateCmd is the command for creating a database.
func CreateCmd(ch *cmdutil.Helper) *cobra.Command {
	createReq := &ps.CreateDatabaseRequest{}

	var flags struct {
		clusterSize       string
		engine            string
		wait              bool
		replicas          *int
		majorVersion      string
		minorVersion      string
		minStorage        int64
		maxStorage        int64
		cloudflareBilling string
		encryptionKeyID   string
	}

	cmd := &cobra.Command{
		Use:   "create <database>",
		Short: "Create a database instance",
		Args:  cmdutil.RequiredArgs("database"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			createReq.Organization = ch.Config.Organization
			createReq.Name = args[0]

			engine, err := parseDatabaseEngine(flags.engine)
			if err != nil {
				return err
			}

			createReq.Kind = engine

			if cmd.Flags().Changed("replicas") {
				createReq.Replicas = flags.replicas
			}

			if flags.minorVersion != "" {
				if flags.majorVersion == "" {
					return fmt.Errorf("--major-version is required with --minor-version")
				}
				if engine != ps.DatabaseEngineNeki {
					return fmt.Errorf("--minor-version is only supported for Neki databases")
				}
			}
			createReq.MajorVersion = flags.majorVersion
			createReq.MinorVersion = flags.minorVersion

			if (cmd.Flags().Changed("min-storage") || cmd.Flags().Changed("max-storage")) && engine != ps.DatabaseEnginePostgres && engine != ps.DatabaseEngineNeki {
				return fmt.Errorf("--min-storage and --max-storage are only supported for Postgres or Neki databases")
			}

			if cmd.Flags().Changed("min-storage") || cmd.Flags().Changed("max-storage") {
				createReq.Storage = &ps.StorageConfig{}
				if cmd.Flags().Changed("min-storage") {
					createReq.Storage.MinimumStorageBytes = &flags.minStorage
				}
				if cmd.Flags().Changed("max-storage") {
					createReq.Storage.MaximumStorageBytes = &flags.maxStorage
				}
			}

			if cmd.Flags().Changed("encryption-key-id") {
				if engine != ps.DatabaseEnginePostgres {
					return errors.New("--encryption-key-id is only supported for Postgres databases")
				}

				createReq.EncryptionKeyID = strings.TrimSpace(flags.encryptionKeyID)
				// The API ignores a blank key, and a key can't be added after creation.
				if createReq.EncryptionKeyID == "" {
					return errors.New("--encryption-key-id cannot be empty")
				}
			}

			if flags.cloudflareBilling != "" {
				billing, err := parseCloudflareBilling(flags.cloudflareBilling, cmd.InOrStdin())
				if err != nil {
					return err
				}
				createReq.CloudflareAccountID = billing.AccountID
				createReq.CloudflareTimestamp = billing.Timestamp
				createReq.CloudflareSignature = billing.Signature
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress("Creating database...")
			defer end()
			database, err := client.Databases.Create(ctx, createReq)
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("organization %s does not exist", printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}
			end()

			if flags.wait {
				end := ch.Printer.PrintProgress(fmt.Sprintf("Waiting until database %s is ready...", printer.BoldBlue(database.Name)))
				defer end()

				getReq := &ps.GetDatabaseRequest{
					Organization: ch.Config.Organization,
					Database:     database.Name,
				}
				database, err = waitUntilReady(ctx, client, ch.Printer, ch.Debug(), getReq)
				if err != nil {
					return err
				}
				end()
			}

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Database %s was successfully created.\n\nView this database in the browser: %s\n", printer.BoldBlue(database.Name), printer.BoldBlue(database.HtmlURL))
				return nil
			}

			return ch.Printer.PrintResource(toDatabase(database))
		},
	}

	cmd.Flags().StringVar(&createReq.Region, "region", "", "region for the database")

	cmd.Flags().StringVar(&createReq.ClusterSize, "cluster-size", "", "cluster size for Scaler Pro databases. Use `pscale size cluster list` to see the valid sizes.")

	flags.replicas = cmd.Flags().Int("replicas", 0, "number of replicas for Postgres or Neki databases. Use 0 for single-node Postgres or 2 or more for HA.")

	cmd.Flags().StringVar(&flags.engine, "engine", string(ps.DatabaseEngineMySQL), "The database engine for the database. Supported values: mysql, postgresql, neki. Defaults to mysql.")
	cmd.RegisterFlagCompletionFunc("engine", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return []cobra.Completion{
			cobra.CompletionWithDesc("mysql", "A Vitess database"),
			cobra.CompletionWithDesc("postgresql", "The fastest cloud Postgres"),
			cobra.CompletionWithDesc("neki", "Sharded PostgreSQL"),
		}, cobra.ShellCompDirectiveNoFileComp
	})

	cmd.Flags().StringVar(&flags.majorVersion, "major-version", "", "For Postgres or Neki databases, the Postgres major version to use. Defaults to the latest available major version.")
	cmd.Flags().StringVar(&flags.minorVersion, "minor-version", "", "For Neki databases, the PostgreSQL minor version to use. Requires --major-version.")
	cmd.RegisterFlagCompletionFunc("major-version", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return []cobra.Completion{
			cobra.CompletionWithDesc("17", "PostgreSQL 17"),
		}, cobra.ShellCompDirectiveNoFileComp
	})

	cmd.RegisterFlagCompletionFunc("region", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return cmdutil.RegionsCompletionFunc(ch, cmd, args, toComplete)
	})

	cmd.RegisterFlagCompletionFunc("cluster-size", func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return cmdutil.ClusterSizesCompletionFunc(ch, cmd, args, toComplete)
	})
	cmd.Flags().Int64Var(&flags.minStorage, "min-storage", 0, "Minimum storage size in bytes")
	cmd.Flags().Int64Var(&flags.maxStorage, "max-storage", 0, "Maximum storage size in bytes for autoscaling")

	cmd.Flags().StringVar(&flags.cloudflareBilling, "cloudflare-billing", "", `Cloudflare billing proof as JSON, or "@-" to read it from stdin.`)
	_ = cmd.Flags().MarkHidden("cloudflare-billing")

	cmd.Flags().StringVar(&flags.encryptionKeyID, "encryption-key-id", "", "For Postgres databases on AWS, the ARN of a multi-region KMS key in the AWS account the database runs in. It encrypts backups and EBS volumes (on Metal, backups only) and can't be changed after creation.")
	_ = cmd.Flags().MarkHidden("encryption-key-id")

	cmd.Flags().BoolVar(&flags.wait, "wait", false, "Wait until the database is ready")

	return cmd
}

type cloudflareBilling struct {
	AccountID string `json:"account_id"`
	Timestamp string `json:"timestamp"`
	Signature string `json:"signature"`
}

func parseCloudflareBilling(value string, stdin io.Reader) (*cloudflareBilling, error) {
	data := []byte(value)
	if value == "@-" {
		var err error
		data, err = io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("reading --cloudflare-billing from stdin: %w", err)
		}
	}

	var billing cloudflareBilling
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&billing); err != nil {
		return nil, fmt.Errorf("parsing --cloudflare-billing JSON: %w", err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return nil, fmt.Errorf("parsing --cloudflare-billing JSON: %w", err)
	}
	if billing.AccountID == "" || billing.Timestamp == "" || billing.Signature == "" {
		return nil, fmt.Errorf(`--cloudflare-billing requires non-empty "account_id", "timestamp", and "signature" fields`)
	}

	return &billing, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func parseDatabaseEngine(engine string) (ps.DatabaseEngine, error) {
	switch engine {
	case "mysql":
		return ps.DatabaseEngineMySQL, nil
	case "postgresql", "postgres":
		return ps.DatabaseEnginePostgres, nil
	case "neki":
		return ps.DatabaseEngineNeki, nil
	default:
		return ps.DatabaseEngineMySQL, fmt.Errorf("invalid database engine %q, supported values: mysql, postgresql, neki", engine)
	}
}

func waitUntilReady(ctx context.Context, client *ps.Client, printer *printer.Printer, debug bool, getReq *ps.GetDatabaseRequest) (*ps.Database, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	startTime := time.Now()
	poll := func() *ps.Database {
		resp, err := client.Databases.Get(ctx, getReq)
		if err != nil {
			if debug {
				printer.Printf("fetching database %s failed: %s", getReq.Database, err)
			}
			return nil
		}

		if resp.State == ps.DatabaseReady {
			return resp
		}

		return nil
	}

	if database := poll(); database != nil {
		return database, nil
	}

	var ticker *time.Ticker

	// Start with 5-second interval for the first minute
	ticker = time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("database creation timed out")
		case <-ticker.C:
			if database := poll(); database != nil {
				return database, nil
			}

			elapsed := time.Since(startTime)
			if elapsed > time.Minute {
				// Switch to 10-second interval after 1 minute
				ticker.Stop()
				ticker = time.NewTicker(10 * time.Second)
			}
		}
	}
}
