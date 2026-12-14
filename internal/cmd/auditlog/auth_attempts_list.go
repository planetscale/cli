package auditlog

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

// 5 requests/minute per organization. Stay under that when has_more is false.
var authAttemptFollowWait = 15 * time.Second

func ListAuthAttemptsCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		cursor  string
		startAt string
		limit   int
		follow  bool
	}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "Stream authentication attempts",
		Long: `List authentication attempts as a newline-delimited JSON stream from the API.

Each request returns rows followed by a next_cursor. Pass --cursor to continue.
--cursor cannot be combined with --start-at. Without either, the API starts at
the beginning of the retention window.

Use --follow to keep polling for new rows. Without --cursor or --start-at,
--follow starts from one minute ago so it does not replay the full retention
window. The API rate-limits callers to 5 requests per minute per organization;
--follow waits 15s between empty polls.

Rows become visible about a minute after they are recorded.`,
		Example: `  pscale audit-log auth-attempts list --org example --start-at 2026-07-22T11:00:00Z
  pscale audit-log auth-attempts list --org example --cursor '<next_cursor>'
  pscale audit-log auth-attempts list --org example --follow`,
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListAuthAttempts(cmd, ch, flags.cursor, flags.startAt, flags.limit, flags.follow)
		},
	}

	cmd.Flags().StringVar(&flags.cursor, "cursor", "", "Resume from the next_cursor of a previous response")
	cmd.Flags().StringVar(&flags.startAt, "start-at", "", "Start at this timestamp (now, today, yesterday, YYYY-MM-DD, local ISO, or RFC3339)")
	cmd.Flags().IntVar(&flags.limit, "limit", 100, "Maximum rows per request (1-50000)")
	cmd.Flags().BoolVar(&flags.follow, "follow", false, "Keep polling for new authentication attempts")
	return cmd
}

func runListAuthAttempts(cmd *cobra.Command, ch *cmdutil.Helper, cursor, startAt string, limit int, follow bool) error {
	ctx := cmd.Context()
	org := ch.Config.Organization

	if cursor != "" && startAt != "" {
		return fmt.Errorf("--cursor cannot be combined with --start-at")
	}
	if limit < 1 || limit > 50000 {
		return fmt.Errorf("--limit must be between 1 and 50000")
	}

	if startAt != "" {
		parsed, err := parseAuthAttemptExportTime("start-at", startAt, time.Now(), time.Local)
		if err != nil {
			return err
		}
		startAt = parsed.Format(time.RFC3339)
	}
	if follow && cursor == "" && startAt == "" {
		startAt = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	}

	client, err := ch.Client()
	if err != nil {
		return err
	}

	if !follow {
		end := ch.Printer.PrintProgress(fmt.Sprintf("Fetching authentication attempts for %s...", printer.BoldBlue(org)))
		defer end()

		page, err := fetchAuthAttempts(ctx, client, org, cursor, startAt, limit)
		if err != nil {
			return err
		}
		end()
		return printAuthAttemptPage(ch, page, false, nil)
	}

	var csvHeader bool
	for {
		page, err := fetchAuthAttempts(ctx, client, org, cursor, startAt, limit)
		if err != nil {
			return err
		}
		if err := printAuthAttemptPage(ch, page, true, &csvHeader); err != nil {
			return err
		}
		cursor = page.NextCursor
		startAt = ""
		wait := time.Duration(0)
		if !page.HasMore {
			wait = authAttemptFollowWait
		}
		if err := waitFollow(ctx, wait); err != nil {
			return err
		}
	}
}

func fetchAuthAttempts(ctx context.Context, client *ps.Client, org, cursor, startAt string, limit int) (*ps.AuthAttemptPage, error) {
	page, err := client.AuthAttempts.List(ctx, &ps.ListAuthAttemptsRequest{
		Organization: org,
		Cursor:       cursor,
		StartAt:      startAt,
		Limit:        limit,
	})
	if err != nil {
		switch cmdutil.ErrCode(err) {
		case ps.ErrNotFound:
			return nil, fmt.Errorf("authentication attempts are unavailable for organization %s", printer.BoldBlue(org))
		default:
			return nil, cmdutil.HandleError(err)
		}
	}
	return page, nil
}

func waitFollow(ctx context.Context, wait time.Duration) error {
	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func printAuthAttemptPage(ch *cmdutil.Helper, page *ps.AuthAttemptPage, follow bool, csvHeader *bool) error {
	if follow {
		switch ch.Printer.Format() {
		case printer.JSON:
			enc := json.NewEncoder(ch.Printer.ResourceOutput())
			enc.SetEscapeHTML(false)
			for _, attempt := range page.Attempts {
				if err := enc.Encode(attempt); err != nil {
					return err
				}
			}
			return nil
		case printer.CSV:
			return writeFollowAuthAttemptCSV(ch, page.Attempts, csvHeader)
		default:
			for _, attempt := range page.Attempts {
				ch.Printer.Printf("%s %s %s %s %s/%s\n",
					attempt.OccurredAt, attempt.Outcome, attempt.Username, attempt.SourceIP, attempt.DatabaseName, attempt.BranchName)
			}
			return nil
		}
	}

	if len(page.Attempts) == 0 && ch.Printer.Format() == printer.Human {
		ch.Printer.Println("No authentication attempts.")
		if page.NextCursor != "" {
			ch.Printer.Printf("Resume with --cursor %s\n", page.NextCursor)
		}
		return nil
	}

	if ch.Printer.Format() == printer.JSON {
		data := page.Attempts
		if data == nil {
			data = []*ps.AuthAttempt{}
		}
		return ch.Printer.PrintJSON(authAttemptListJSON{
			Data:       data,
			NextCursor: page.NextCursor,
			HasMore:    page.HasMore,
		})
	}

	rows := toAuthAttemptPage(page)
	if err := ch.Printer.PrintResource(rows); err != nil {
		return err
	}
	if ch.Printer.Format() == printer.Human && page.HasMore {
		ch.Printer.Printf("More results: pass --cursor %s\n", page.NextCursor)
	}
	return nil
}

func writeFollowAuthAttemptCSV(ch *cmdutil.Helper, attempts []*ps.AuthAttempt, wroteHeader *bool) error {
	if len(attempts) == 0 {
		return nil
	}
	w := csv.NewWriter(ch.Printer.ResourceOutput())
	if wroteHeader != nil && !*wroteHeader {
		if err := w.Write([]string{"id", "occurred_at", "outcome", "username", "source_ip", "database", "branch"}); err != nil {
			return err
		}
		*wroteHeader = true
	}
	for _, attempt := range attempts {
		if err := w.Write([]string{
			attempt.ID,
			attempt.OccurredAt,
			attempt.Outcome,
			attempt.Username,
			attempt.SourceIP,
			attempt.DatabaseName,
			attempt.BranchName,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

type authAttemptListJSON struct {
	Data       []*ps.AuthAttempt `json:"data"`
	NextCursor string            `json:"next_cursor"`
	HasMore    bool              `json:"has_more"`
}

type authAttemptRow struct {
	ID         string `header:"id" json:"id"`
	OccurredAt string `header:"occurred_at" json:"occurred_at"`
	Outcome    string `header:"outcome" json:"outcome"`
	Username   string `header:"username" json:"username"`
	SourceIP   string `header:"source_ip" json:"source_ip"`
	Database   string `header:"database" json:"database"`
	Branch     string `header:"branch" json:"branch"`
	NextCursor string `header:"next_cursor" json:"next_cursor"`
	HasMore    bool   `header:"has_more" json:"has_more"`

	orig *ps.AuthAttempt
}

func (a *authAttemptRow) MarshalJSON() ([]byte, error) {
	return json.MarshalIndent(a.orig, "", "  ")
}

func (a *authAttemptRow) MarshalCSVValue() interface{} {
	return []*authAttemptRow{a}
}

func toAuthAttempt(attempt *ps.AuthAttempt) *authAttemptRow {
	return &authAttemptRow{
		ID:         attempt.ID,
		OccurredAt: attempt.OccurredAt,
		Outcome:    attempt.Outcome,
		Username:   attempt.Username,
		SourceIP:   attempt.SourceIP,
		Database:   attempt.DatabaseName,
		Branch:     attempt.BranchName,
		orig:       attempt,
	}
}

func toAuthAttempts(attempts []*ps.AuthAttempt) []*authAttemptRow {
	out := make([]*authAttemptRow, 0, len(attempts))
	for _, attempt := range attempts {
		out = append(out, toAuthAttempt(attempt))
	}
	return out
}

func toAuthAttemptPage(page *ps.AuthAttemptPage) []*authAttemptRow {
	rows := toAuthAttempts(page.Attempts)
	if len(rows) == 0 {
		return []*authAttemptRow{{
			NextCursor: page.NextCursor,
			HasMore:    page.HasMore,
		}}
	}
	for _, row := range rows {
		row.NextCursor = page.NextCursor
		row.HasMore = page.HasMore
	}
	return rows
}
