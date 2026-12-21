package planetscale

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"time"
)

// EventsService lists stored database events of one type.
type EventsService interface {
	List(context.Context, *ListEventsRequest, ...ListOption) ([]*DatabaseEvent, error)
}

// DatabaseEvent is one stored database event.
type DatabaseEvent struct {
	ID         string               `json:"id"`
	OccurredAt time.Time            `json:"occurred_at"`
	Payload    DatabaseEventPayload `json:"payload"`
}

// DatabaseEventPayload is the event body, matching a webhook delivery.
type DatabaseEventPayload struct {
	Timestamp    int64           `json:"timestamp"`
	Event        string          `json:"event"`
	Organization string          `json:"organization"`
	Database     string          `json:"database"`
	Resource     json.RawMessage `json:"resource"`
}

type ListEventsRequest struct {
	Organization string
	Database     string
	Type         string
	Branch       string
}

type eventsService struct {
	client *Client
}

var _ EventsService = &eventsService{}

func (s *eventsService) List(ctx context.Context, listReq *ListEventsRequest, opts ...ListOption) ([]*DatabaseEvent, error) {
	listOpts := defaultListOptions(opts...)
	if listReq.Type != "" {
		listOpts.URLValues.Set("type", listReq.Type)
	}
	if listReq.Branch != "" {
		listOpts.URLValues.Set("branch", listReq.Branch)
	}

	req, err := s.client.newRequest(http.MethodGet, eventsAPIPath(listReq.Organization, listReq.Database), nil, WithQueryParams(*listOpts.URLValues))
	if err != nil {
		return nil, fmt.Errorf("error creating request for list events: %w", err)
	}

	resp := &CursorPaginatedResponse[*DatabaseEvent]{}
	if err := s.client.do(ctx, req, resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func eventsAPIPath(org, db string) string {
	return path.Join("v1/organizations", org, "databases", db, "events")
}
