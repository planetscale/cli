package planetscale

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"time"
)

// BranchTTL is the idle period, in seconds, after which a development branch
// is deleted. Never is encoded as JSON null and means the branch never expires.
type BranchTTL = UpdateServiceTokenTTL

// BranchTTLPreview lists existing branches and when each would expire under TTL.
type BranchTTLPreview struct {
	TTL              int                       `json:"ttl"`
	MinimumExpiresAt time.Time                 `json:"minimum_expires_at"`
	Branches         []*BranchTTLPreviewBranch `json:"branches"`
}

// BranchTTLPreviewBranch is one branch in a BranchTTLPreview.
type BranchTTLPreviewBranch struct {
	ID                   string     `json:"id"`
	Name                 string     `json:"name"`
	CreatedAt            time.Time  `json:"created_at"`
	LastActivityAt       *time.Time `json:"last_activity_at"`
	ExpiresAt            time.Time  `json:"expires_at"`
	HasOpenDeployRequest bool       `json:"has_open_deploy_request"`
}

// PreviewBranchTTLRequest previews applying a TTL to existing branches.
// A zero TTL uses the database's saved default.
type PreviewBranchTTLRequest struct {
	Organization string `json:"-"`
	Database     string `json:"-"`
	TTL          int    `json:"-"`
}

// ApplyBranchTTLRequest applies the database's saved default TTL to the
// previewed branches in BranchIDs.
type ApplyBranchTTLRequest struct {
	Organization string   `json:"-"`
	Database     string   `json:"-"`
	TTL          int      `json:"ttl"`
	BranchIDs    []string `json:"branch_ids"`
}

func (ds *databasesService) PreviewBranchTTL(ctx context.Context, previewReq *PreviewBranchTTLRequest) (*BranchTTLPreview, error) {
	pathStr := path.Join(databasesAPIPath(previewReq.Organization), previewReq.Database, "branch-ttl-preview")
	v := url.Values{}
	if previewReq.TTL != 0 {
		v.Set("ttl", strconv.Itoa(previewReq.TTL))
	}

	req, err := ds.client.newRequest(http.MethodGet, pathStr, nil, WithQueryParams(v))
	if err != nil {
		return nil, fmt.Errorf("error creating request for branch ttl preview: %w", err)
	}

	preview := &BranchTTLPreview{}
	if err := ds.client.do(ctx, req, preview); err != nil {
		return nil, err
	}
	return preview, nil
}

// ApplyBranchTTL returns the branches that were updated.
func (ds *databasesService) ApplyBranchTTL(ctx context.Context, applyReq *ApplyBranchTTLRequest) (*BranchTTLPreview, error) {
	pathStr := path.Join(databasesAPIPath(applyReq.Organization), applyReq.Database, "branch-ttl")
	req, err := ds.client.newRequest(http.MethodPost, pathStr, applyReq)
	if err != nil {
		return nil, fmt.Errorf("error creating request for apply branch ttl: %w", err)
	}

	applied := &BranchTTLPreview{}
	if err := ds.client.do(ctx, req, applied); err != nil {
		return nil, err
	}
	return applied, nil
}
