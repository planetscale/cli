package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

type deletedDatabase struct {
	ID              string `header:"id" json:"id"`
	Name            string `header:"name" json:"name"`
	Kind            string `header:"kind" json:"kind"`
	DeletedAt       int64  `header:"deleted_at,timestamp(ms|utc|RFC3339)" json:"deleted_at"`
	RestorableUntil *int64 `header:"restorable_until,timestamp(ms|utc|RFC3339)" json:"restorable_until"`
	Restorable      bool   `header:"restorable" json:"restorable"`

	orig *ps.DeletedDatabase
}

func (d *deletedDatabase) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.orig)
}

func listDeleted(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, page, perPage int) error {
	end := ch.Printer.PrintProgress("Fetching deleted databases...")
	defer end()

	result, err := fetchDeleted(ctx, ch, client, page, perPage)
	if err != nil {
		return err
	}
	end()

	if len(result.Data) == 0 && ch.Printer.Format() == printer.Human {
		if page <= 1 {
			ch.Printer.Println("No recently deleted databases found.")
		} else {
			ch.Printer.Println("No deleted databases found on this page.")
		}
		return nil
	}

	rows := make([]*deletedDatabase, 0, len(result.Data))
	for _, db := range result.Data {
		rows = append(rows, &deletedDatabase{
			ID:              db.ID,
			Name:            db.Name,
			Kind:            string(db.Kind),
			DeletedAt:       printer.GetMilliseconds(db.DeletedAt),
			RestorableUntil: printer.GetMillisecondsIfExists(db.RestorableUntil),
			Restorable:      db.Restorable,
			orig:            db,
		})
	}
	return ch.Printer.PrintResource(rows)
}

func fetchDeleted(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, page, perPage int) (*ps.DeletedDatabasePage, error) {
	result, err := client.Databases.ListDeleted(ctx, &ps.ListDatabasesRequest{
		Organization: ch.Config.Organization,
	}, ps.WithPage(page), ps.WithPerPage(perPage))
	if err != nil {
		if cmdutil.ErrCode(err) == ps.ErrNotFound {
			return nil, fmt.Errorf("restoring deleted databases is not available for organization %s", printer.BoldBlue(ch.Config.Organization))
		}
		return nil, cmdutil.HandleError(err)
	}
	return result, nil
}

// RestoreDeletedCmd restores a recently deleted database.
func RestoreDeletedCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		name  string
		force bool
	}

	cmd := &cobra.Command{
		Use:   "restore <id-or-name>",
		Short: "Restore a recently deleted database",
		Long: `Restore a recently deleted database from its latest backup.

Only the default branch is restored. On Postgres, existing credentials and
connection strings keep working. On Vitess, credentials are not restored, so
you need to create new ones afterwards. Find deleted databases and their IDs
with 'pscale database list --deleted'.`,
		Args: cmdutil.ExactArgs("id-or-name"),
		// Hidden until restoring deleted databases is generally available.
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			org := ch.Config.Organization

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress("Fetching deleted databases...")
			target, err := findDeleted(ctx, ch, client, args[0])
			end()
			if err != nil {
				return err
			}

			if !target.Restorable {
				return fmt.Errorf("database %s cannot be restored: %s", printer.BoldBlue(target.Name), unavailableReason(target))
			}
			name := target.Name
			if flags.name != "" && target.Kind == ps.DatabaseEnginePostgres {
				name = flags.name
			} else if target.NameTaken {
				return nameTakenError(target, name)
			} else if flags.name != "" {
				return errors.New("--name is only supported for Postgres databases")
			}

			if !flags.force {
				printRestoreSummary(ch.Printer, target, flags.name)
				if err := ch.Printer.ConfirmCommand(target.Name, "restore database", "restore of database"); err != nil {
					return err
				}
			}

			end = ch.Printer.PrintProgress(fmt.Sprintf("Restoring database %s...", printer.BoldBlue(target.Name)))
			defer end()
			db, err := client.Databases.RestoreDeleted(ctx, &ps.RestoreDeletedDatabaseRequest{
				Organization: org,
				ID:           target.ID,
				Name:         flags.name,
			})
			if err != nil {
				if perr, ok := errors.AsType[*ps.Error](err); ok && perr.APICode == "name_taken" {
					return nameTakenError(target, name)
				}
				if cmdutil.ErrCode(err) == ps.ErrNotFound {
					return fmt.Errorf("deleted database %s does not exist in organization %s", printer.BoldBlue(target.ID), printer.BoldBlue(org))
				}
				return cmdutil.HandleError(err)
			}
			end()

			if ch.Printer.Format() != printer.Human {
				return ch.Printer.PrintResource(toDatabase(db))
			}

			credentials := "Create new credentials once it's ready."
			if target.Kind == ps.DatabaseEnginePostgres {
				credentials = "Your existing credentials will work once it's ready."
			}
			ch.Printer.Printf("Database %s is being restored. %s\n", printer.BoldBlue(db.Name), credentials)
			ch.Printer.Printf("Check its progress with: pscale branch show %s %s --org %s\n", db.Name, target.DefaultBranch, org)
			return nil
		},
	}

	cmd.Flags().StringVar(&flags.name, "name", "", "New name for the restored database (Postgres only)")
	cmd.Flags().BoolVar(&flags.force, "force", false, "Restore a database without confirmation")
	return cmd
}

// findDeleted walks every page because an exact ID on a later page wins over
// a name, and several deleted databases can share a name.
func findDeleted(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, idOrName string) (*ps.DeletedDatabase, error) {
	var newest *ps.DeletedDatabase
	var restorable []*ps.DeletedDatabase

	for page := 1; ; {
		result, err := fetchDeleted(ctx, ch, client, page, 200)
		if err != nil {
			return nil, err
		}
		for _, db := range result.Data {
			if db.ID == idOrName {
				return db, nil
			}
			if db.Name != idOrName {
				continue
			}
			if newest == nil {
				newest = db
			}
			if db.Restorable {
				restorable = append(restorable, db)
			}
		}
		if result.NextPage == nil {
			break
		}
		page = *result.NextPage
	}

	switch {
	case len(restorable) > 1:
		ids := make([]string, len(restorable))
		for i, db := range restorable {
			ids[i] = db.ID
		}
		return nil, fmt.Errorf("multiple restorable databases are named %s, use an ID instead: %s", printer.BoldBlue(idOrName), strings.Join(ids, ", "))
	case len(restorable) == 1:
		return restorable[0], nil
	case newest != nil:
		return newest, nil
	}
	return nil, fmt.Errorf("deleted database %s does not exist in organization %s", printer.BoldBlue(idOrName), printer.BoldBlue(ch.Config.Organization))
}

func unavailableReason(db *ps.DeletedDatabase) string {
	reason := ""
	if db.UnavailableReason != nil {
		reason = *db.UnavailableReason
	}
	switch reason {
	case "expired":
		return "restore window ended"
	case "no_backup":
		return "no backup available"
	case "not_ready":
		return "wasn't active when deleted"
	default:
		return "contact support to restore"
	}
}

func nameTakenError(db *ps.DeletedDatabase, name string) error {
	if db.Kind == ps.DatabaseEnginePostgres {
		return fmt.Errorf("a database named %s already exists. Choose a new name with --name", printer.BoldBlue(name))
	}
	return fmt.Errorf("a database named %s already exists. Vitess databases must keep their original name. Delete the other database or contact support", printer.BoldBlue(name))
}

func printRestoreSummary(p *printer.Printer, db *ps.DeletedDatabase, newName string) {
	backup := "the latest backup"
	if db.BackupCompletedAt != nil {
		backup = "the backup taken " + db.BackupCompletedAt.UTC().Format("Jan 2, 2006 at 15:04 UTC")
	}
	cluster := ""
	if db.ClusterSize != nil {
		cluster = "as a " + *db.ClusterSize + " cluster "
	}
	name := "its original name"
	if newName != "" {
		name = "the new name " + printer.BoldBlue(newName)
	}

	p.Printf("Restore %s?\n", printer.BoldBlue(db.Name))
	p.Printf("- We'll restore the %s branch from %s. Changes made after that backup are lost.\n", printer.Bold(db.DefaultBranch), backup)
	p.Printf("- It comes back %sin %s with %s.\n", cluster, db.Region, name)
	if db.Kind == ps.DatabaseEnginePostgres {
		p.Println("- Your existing credentials and connection strings will keep working.")
		p.Println("- Other branches, backups, custom configuration, IP restrictions, dedicated PgBouncers, dedicated read replicas, OIDC settings, webhooks and database members aren't restored.")
	} else {
		p.Println("- You'll need to create new credentials and update your connection strings.")
		p.Println("- Other branches, credentials, backups, custom configuration, IP restrictions, webhooks and database members aren't restored.")
	}
	p.Println("- Billing resumes now and includes the time since deletion in this billing period.")
}
