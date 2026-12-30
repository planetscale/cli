package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"

	"github.com/planetscale/cli/internal/planetscale"

	"github.com/AlecAivazis/survey/v2"
	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"
)

// askDeleteConfirmation is replaced in tests.
var askDeleteConfirmation = survey.AskOne

// DeleteCmd is the Cobra command for deleting a database for an authenticated
// user.
func DeleteCmd(ch *cmdutil.Helper) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "delete <database>",
		Short:   "Delete a database instance",
		Args:    cmdutil.RequiredArgs("database"),
		Aliases: []string{"rm"},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			if !force {
				if ch.Printer.Format() != printer.Human {
					return fmt.Errorf(`cannot delete database with the output format "%s" (run with --force to override)`, ch.Printer.Format())
				}

				if !printer.IsTTY {
					return fmt.Errorf("cannot confirm deletion of database %q (run with --force to override)", name)
				}

				db, err := client.Databases.Get(ctx, &planetscale.GetDatabaseRequest{
					Organization: ch.Config.Organization,
					Database:     name,
				})
				if err != nil {
					switch cmdutil.ErrCode(err) {
					case planetscale.ErrNotFound:
						return fmt.Errorf("database %s does not exist in organization %s",
							printer.BoldBlue(name), printer.BoldBlue(ch.Config.Organization))
					default:
						return cmdutil.HandleError(err)
					}
				}

				printDeletionPreview(ctx, ch, client, name, db.MultipleAdminsRequiredForDeletion)

				confirmationMessage := fmt.Sprintf("%s %s %s", printer.Bold("Please type"), printer.BoldBlue(name), printer.Bold("to confirm:"))

				prompt := &survey.Input{
					Message: confirmationMessage,
				}

				var userInput string
				err = askDeleteConfirmation(prompt, &userInput)
				if err != nil {
					if err == terminal.InterruptErr {
						os.Exit(0)
					} else {
						return err
					}
				}

				if userInput != name {
					return errors.New("incorrect database name entered, skipping database deletion")
				}
			}

			end := ch.Printer.PrintProgress(fmt.Sprintf("Deleting database %s...", printer.BoldBlue(name)))
			defer end()

			dbr, err := client.Databases.Delete(ctx, &planetscale.DeleteDatabaseRequest{
				Organization: ch.Config.Organization,
				Database:     name,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case planetscale.ErrNotFound:
					return fmt.Errorf("database %s does not exist in organization %s",
						printer.BoldBlue(name), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}

			end()

			if dbr != nil {
				return &cmdutil.Error{
					Msg:      fmt.Sprintf("A deletion request for database %s was successfully created. Database will be deleted after another database administrator also requests deletion.", printer.BoldBlue(name)),
					ExitCode: cmdutil.ActionRequestedExitCode,
				}
			}

			if ch.Printer.Format() == printer.Human {
				ch.Printer.Printf("Database %s was successfully deleted.\n", printer.BoldBlue(name))
				return nil
			}

			return ch.Printer.PrintResource(
				map[string]string{
					"result":   "database deleted",
					"database": name,
				},
			)
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Delete a database without confirmation")
	return cmd
}

// printDeletionPreview warns about recent traffic before a deletion is
// confirmed. The preview is advisory, so any failure is ignored.
func printDeletionPreview(ctx context.Context, ch *cmdutil.Helper, client *planetscale.Client, name string, multiAdmin bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	preview, err := client.Databases.GetDeletionPreview(ctx, &planetscale.GetDatabaseRequest{
		Organization: ch.Config.Organization,
		Database:     name,
	})
	if err != nil || preview.WindowHours <= 0 {
		return
	}

	if preview.InUse {
		var traffic []string
		if preview.QueryCount > 0 {
			traffic = append(traffic, "ran "+humanize.Comma(preview.QueryCount)+" queries")
		}
		if preview.EgressBytes > 0 {
			traffic = append(traffic, "sent "+humanize.IBytes(uint64(preview.EgressBytes))+" of data")
		}

		warning := printer.BoldRed("This database is in use.")
		if len(traffic) > 0 {
			warning += fmt.Sprintf(" In the last %d hours it %s.", preview.WindowHours, strings.Join(traffic, " and "))
		}
		if preview.LastActivityAt != nil {
			warning += fmt.Sprintf(" Last activity was %s.", humanize.Time(*preview.LastActivityAt))
		}
		ch.Printer.Println(warning + " Deleting it will break any application still using it.")
	} else {
		ch.Printer.Printf("No significant traffic in the last %d hours.\n", preview.WindowHours)
	}

	if hours := preview.RestoreWindowHours; hours > 0 {
		count, unit := hours, "hour"
		if hours%24 == 0 {
			count, unit = hours/24, "day"
		}
		if count != 1 {
			unit += "s"
		}
		when := "immediately"
		if multiAdmin {
			when = "as soon as it is deleted"
		}
		ch.Printer.Printf("This database will go offline %s. An organization admin can restore only its default branch from the latest backup for %d %s.\n", when, count, unit)
	}
}
