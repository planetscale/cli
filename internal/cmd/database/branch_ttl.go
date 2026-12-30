package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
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
	Preview        *ps.BranchTTLPreview `json:"preview"`
	ConfirmationID string               `json:"confirmation_id,omitempty"`
}

// applyBranchTTL previews the default TTL on existing branches and changes
// nothing, including the saved default, until the user confirms.
func applyBranchTTL(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, req *ps.UpdateDatabaseSettingsRequest, confirm string) error {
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

	confirmed := confirm != "" && confirm == branchTTLConfirmationID(preview)
	if confirm != "" && !confirmed {
		msg := "the confirmation ID does not match the current preview; nothing was changed"
		if count == 0 {
			return fmt.Errorf("%s (no existing branches are eligible)", msg)
		}
		return requestBranchTTLConfirmation(p, preview, rule, msg)
	}

	if count > 0 && !confirmed {
		if p.Format() != printer.Human || !printer.IsTTY {
			return requestBranchTTLConfirmation(p, preview, rule, "applying the default branch TTL to existing branches requires confirmation")
		}
		if err := printBranchTTLReview(p, preview, rule); err != nil {
			return err
		}
		if err := p.ConfirmCommand(name, "apply the default branch TTL to existing branches", "applying the default branch TTL to"); err != nil {
			return err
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
			if id := branchTTLConfirmationID(fresh); id != "" {
				resp.NextSteps[0] = "Review the updated preview, then re-run the same command with --confirm " + id
			}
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
	if err := p.PrintJSON(branchTTLError{JSONErrorResponse: resp, Preview: preview, ConfirmationID: branchTTLConfirmationID(preview)}); err != nil {
		return err
	}
	return cmdutil.JSONReportedError(exitCode)
}

// branchTTLConfirmationID identifies the previewed TTL and set of branches.
// Expiry times are left out because they move between runs.
func branchTTLConfirmationID(preview *ps.BranchTTLPreview) string {
	if len(preview.Branches) == 0 {
		return ""
	}
	ids := make([]string, 0, len(preview.Branches))
	for _, b := range preview.Branches {
		ids = append(ids, b.ID)
	}
	slices.Sort(ids)
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%s", preview.TTL, strings.Join(ids, ",")))
	return hex.EncodeToString(sum[:8])
}

// requestBranchTTLConfirmation shows the preview and stops, telling the caller
// how to confirm exactly these branches.
func requestBranchTTLConfirmation(p *printer.Printer, preview *ps.BranchTTLPreview, rule, msg string) error {
	retry := fmt.Sprintf("re-run the same command with --confirm %s", branchTTLConfirmationID(preview))
	if p.Format() == printer.JSON {
		return reportBranchTTLError(p, cmdutil.JSONErrorResponse{
			Status:    "action_required",
			Error:     msg,
			Issues:    []cmdutil.JSONErrorIssue{{Code: "CONFIRMATION_REQUIRED", Message: msg}},
			NextSteps: []string{"Ask the user to approve applying the TTL to the previewed branches", "After approval, " + retry},
		}, preview, cmdutil.ActionRequestedExitCode)
	}
	if err := printBranchTTLReview(p, preview, rule); err != nil {
		return err
	}
	return fmt.Errorf("%s (%s to apply it to these branches)", msg, retry)
}

func printBranchTTLReview(p *printer.Printer, preview *ps.BranchTTLPreview, rule string) error {
	p.Printf("These existing branches will auto-delete after %s idle. Activity postpones deletion.\n\n", rule)
	return printBranchTTLPreview(p, preview)
}
