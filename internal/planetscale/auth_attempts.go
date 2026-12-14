package planetscale

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
)

const ndjsonMediaType = "application/x-ndjson"

// AuthAttemptsService streams organization authentication attempts.
type AuthAttemptsService interface {
	List(context.Context, *ListAuthAttemptsRequest) (*AuthAttemptPage, error)
}

// AuthAttempt is one recorded attempt to authenticate against a database.
type AuthAttempt struct {
	ID               string  `json:"id"`
	OccurredAt       string  `json:"occurred_at"`
	SourceIP         string  `json:"source_ip"`
	SourcePort       int     `json:"source_port"`
	OrganizationID   string  `json:"organization_id"`
	OrganizationName string  `json:"organization_name"`
	DatabaseID       string  `json:"database_id"`
	DatabaseName     string  `json:"database_name"`
	BranchID         string  `json:"branch_id"`
	BranchName       string  `json:"branch_name"`
	Username         string  `json:"username"`
	StartupDatabase  string  `json:"startup_database"`
	Outcome          string  `json:"outcome"`
	FailureReason    string  `json:"failure_reason"`
	SQLState         string  `json:"sqlstate"`
	BackendRoute     string  `json:"backend_route"`
	AuthProtocol     string  `json:"auth_protocol"`
	TLSVersion       *string `json:"tls_version,omitempty"`
	TLSCipher        *string `json:"tls_cipher,omitempty"`
	TLSGroup         *string `json:"tls_group,omitempty"`
}

// AuthAttemptPage is one NDJSON response from the auth-attempts stream:
// rows followed by a {next_cursor, has_more} trailer.
type AuthAttemptPage struct {
	Attempts   []*AuthAttempt
	NextCursor string
	HasMore    bool
}

type ListAuthAttemptsRequest struct {
	Organization string
	Cursor       string
	StartAt      string
	Limit        int
}

type authAttemptTrailer struct {
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

type authAttemptsService struct {
	client *Client
}

var _ AuthAttemptsService = &authAttemptsService{}

func (s *authAttemptsService) List(ctx context.Context, listReq *ListAuthAttemptsRequest) (*AuthAttemptPage, error) {
	if listReq.Cursor != "" && listReq.StartAt != "" {
		return nil, fmt.Errorf("pass either cursor or start_at, not both")
	}

	listOpts := defaultListOptions()
	if listReq.Cursor != "" {
		listOpts.URLValues.Set("cursor", listReq.Cursor)
	}
	if listReq.StartAt != "" {
		listOpts.URLValues.Set("start_at", listReq.StartAt)
	}
	if listReq.Limit > 0 {
		listOpts.URLValues.Set("limit", fmt.Sprintf("%d", listReq.Limit))
	}

	req, err := s.client.newRequest(http.MethodGet, authAttemptsAPIPath(listReq.Organization), nil, WithQueryParams(*listOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request for list auth attempts: %w", err)
	}
	req.Header.Set("Accept", ndjsonMediaType)

	res, err := s.client.client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode >= 400 {
		return nil, s.client.handleResponse(ctx, res, nil)
	}

	page := &AuthAttemptPage{Attempts: []*AuthAttempt{}}
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(nil, 1024*1024)

	var last []byte
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		if last != nil {
			attempt := &AuthAttempt{}
			if err := json.Unmarshal(last, attempt); err != nil {
				return nil, fmt.Errorf("malformed auth attempt row: %w", err)
			}
			page.Attempts = append(page.Attempts, attempt)
		}
		last = append([]byte(nil), line...)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading auth attempt stream: %w", err)
	}
	if last == nil {
		return nil, fmt.Errorf("auth attempt stream ended without a pagination line; retry with the same cursor")
	}

	var trailer authAttemptTrailer
	if err := json.Unmarshal(last, &trailer); err != nil || trailer.NextCursor == "" {
		return nil, fmt.Errorf("auth attempt stream ended without a pagination line; retry with the same cursor")
	}
	page.NextCursor = trailer.NextCursor
	page.HasMore = trailer.HasMore
	return page, nil
}

func authAttemptsAPIPath(org string) string {
	return path.Join("v1/organizations", org, "auth-attempts")
}
