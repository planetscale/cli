package database

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

type branchTTLRow struct {
	Name                 string `header:"branch" csv:"branch"`
	CreatedAt            string `header:"created_at" csv:"created_at"`
	LastActivityAt       string `header:"last_activity_at" csv:"last_activity_at"`
	ExpiresAt            string `header:"expires_at" csv:"expires_at"`
	HasOpenDeployRequest bool   `header:"open_deploy_request" csv:"open_deploy_request"`
}

type branchTTLError struct {
	cmdutil.JSONErrorResponse
	Preview *ps.BranchTTLPreview `json:"preview"`
}

// applyBranchTTL previews the default TTL on existing branches and changes
// nothing, including the saved default, until the user confirms.
func applyBranchTTL(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, req *ps.UpdateDatabaseSettingsRequest, force bool) error {
	org, name := req.Organization, req.Database
	p := ch.Printer

	end := p.PrintProgress(fmt.Sprintf("Checking existing branches in %s...", printer.BoldBlue(name)))
	defer end()

	db, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{Organization: org, Database: name})
	if err != nil {
		if cmdutil.ErrCode(err) == ps.ErrNotFound {
			return fmt.Errorf("database %s does not exist in organization %s", printer.BoldBlue(name), printer.BoldBlue(org))
		}
		return cmdutil.HandleError(err)
	}

	previewReq := &ps.PreviewBranchTTLRequest{Organization: org, Database: name}
	if req.DefaultBranchTTL != nil {
		previewReq.TTL = req.DefaultBranchTTL.Seconds
	}
	preview, err := client.Databases.PreviewBranchTTL(ctx, previewReq)
	if err != nil {
		if cmdutil.ErrCode(err) == ps.ErrNotFound {
			return fmt.Errorf("branch TTL is not available for database %s", printer.BoldBlue(name))
		}
		return cmdutil.HandleError(err)
	}
	end()

	save := preview.TTL != db.DefaultBranchTTL
	rule := cmdutil.FormatBranchTTL(preview.TTL)
	count := len(preview.Branches)

	if count > 0 {
		if p.Format() == printer.Human || (p.Format() == printer.CSV && !force) {
			p.Printf("These existing branches will auto-delete after %s idle. Activity postpones deletion.\n\n", rule)
			if err := printBranchTTLPreview(p, preview); err != nil {
				return err
			}
		}
		if !force {
			err := p.ConfirmCommand(name, "apply the default branch TTL to existing branches", "applying the default branch TTL to")
			if p.Format() == printer.JSON {
				return reportBranchTTLError(p, cmdutil.GlobalJSONError(err), preview, cmdutil.ActionRequestedExitCode)
			}
			if err != nil {
				return err
			}
		}
	}

	if save {
		req.DefaultBranchTTL = &ps.BranchTTL{Seconds: preview.TTL}
		if _, err := client.Databases.UpdateSettings(ctx, req); err != nil {
			return cmdutil.HandleError(err)
		}
	}

	if count == 0 {
		if p.Format() == printer.Human {
			p.Printf("No existing branches in %s are eligible. New development branches will auto-delete after %s idle.\n", printer.BoldBlue(name), rule)
			return nil
		}
		return printBranchTTLPreview(p, preview)
	}

	ids := make([]string, 0, count)
	for _, b := range preview.Branches {
		ids = append(ids, b.ID)
	}
	applied, err := client.Databases.ApplyBranchTTL(ctx, &ps.ApplyBranchTTLRequest{
		Organization: org,
		Database:     name,
		TTL:          preview.TTL,
		BranchIDs:    ids,
	})
	if err != nil {
		err = cmdutil.HandleError(err)
		if save {
			err = fmt.Errorf("the default branch TTL was saved, but applying it to existing branches failed: %w", err)
		}

		var apiErr *ps.Error
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusConflict {
			return err
		}
		err = fmt.Errorf("%w (re-run the command to review and confirm again)", err)
		fresh, freshErr := client.Databases.PreviewBranchTTL(ctx, previewReq)
		if freshErr != nil {
			return err
		}
		if p.Format() == printer.JSON {
			resp := cmdutil.GlobalJSONError(apiErr)
			resp.Error = err.Error()
			resp.Issues[0].Message = resp.Error
			resp.NextSteps = []string{"Review the updated preview, then re-run the same command"}
			return reportBranchTTLError(p, resp, fresh, cmdutil.FatalErrExitCode)
		}
		if len(fresh.Branches) > 0 {
			p.Println("Updated preview:")
			if printErr := printBranchTTLPreview(p, fresh); printErr != nil {
				return printErr
			}
		}
		return err
	}

	if p.Format() == printer.Human {
		p.Printf("Applied the TTL to the previewed branches in %s. They now auto-delete after %s idle.\n", printer.BoldBlue(name), rule)
		return nil
	}
	return printBranchTTLPreview(p, applied)
}

func printBranchTTLPreview(p *printer.Printer, preview *ps.BranchTTLPreview) error {
	if p.Format() == printer.JSON {
		return p.PrintJSON(preview)
	}
	rows := make([]branchTTLRow, 0, len(preview.Branches))
	for _, b := range preview.Branches {
		last := "none"
		if b.LastActivityAt != nil {
			last = b.LastActivityAt.UTC().Format(time.RFC3339)
		}
		rows = append(rows, branchTTLRow{
			Name:                 b.Name,
			CreatedAt:            b.CreatedAt.UTC().Format(time.RFC3339),
			LastActivityAt:       last,
			ExpiresAt:            b.ExpiresAt.UTC().Format(time.RFC3339),
			HasOpenDeployRequest: b.HasOpenDeployRequest,
		})
	}
	return p.PrintResource(rows)
}

func reportBranchTTLError(p *printer.Printer, resp cmdutil.JSONErrorResponse, preview *ps.BranchTTLPreview, exitCode int) error {
	if err := p.PrintJSON(branchTTLError{JSONErrorResponse: resp, Preview: preview}); err != nil {
		return err
	}
	return cmdutil.JSONReportedError(exitCode)
}
