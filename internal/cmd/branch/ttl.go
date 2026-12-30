package branch

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"
)

const branchTTLFlagHelp = `Delete the branch after this long without activity, between 1h and 90d (for example 7d), or "never"`

var expiryPausedReasons = map[string]string{
	"deploy_request_pending": "Waiting for a deploy request to finish checking changes.",
	"deployment_in_progress": "A deployment is in progress.",
	"branch_not_ready":       "The branch is not ready.",
	"operation_in_progress":  "An operation is in progress on this branch.",
	"has_dependents":         "Other resources depend on this branch.",
	"activity_unavailable":   "Activity data is unavailable for this branch.",
	"protected":              "This branch is protected from deletion.",
	"deletion_failed":        "The branch could not be deleted. Deletion will be retried.",
}

// printBranchTTL shows the idle rule. expires_at is only recomputed once
// reached, so it is not shown as a deadline.
func printBranchTTL(p *printer.Printer, ttl int, pausedReason string) {
	if ttl == 0 || p.Format() != printer.Human {
		return
	}

	reason := expiryPausedReasons[pausedReason]
	switch {
	case pausedReason == "":
		p.Printf("Auto-deletes after %s idle\n", cmdutil.FormatBranchTTL(ttl))
		return
	case pausedReason == "open_deploy_request":
		limit := cmdutil.FormatBranchTTL(max(ttl, 30*86400))
		reason = fmt.Sprintf("An open deploy request is delaying deletion. The branch will be deleted after %s without activity.", limit)
	case reason == "":
		p.Println("Auto-delete paused")
		return
	}
	p.Printf("Auto-delete paused: %s\n", reason)
}
