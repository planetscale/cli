package planetscale

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
)

func TestEvents_List(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/app/events")
		c.Assert(r.URL.Query().Get("type"), qt.Equals, "branch.ready")
		c.Assert(r.URL.Query().Get("branch"), qt.Equals, "main")
		c.Assert(r.URL.Query().Get("starting_after"), qt.Equals, "evt_0")
		c.Assert(r.URL.Query().Get("limit"), qt.Equals, "10")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{
			"type": "list",
			"has_next": true,
			"has_prev": false,
			"cursor_start": "evt_1",
			"cursor_end": "evt_1",
			"data": [{
				"id": "evt_1",
				"occurred_at": "2021-01-14T10:19:23.000Z",
				"payload": {
					"timestamp": 1610620763,
					"event": "branch.ready",
					"organization": "my-org",
					"database": "app",
					"resource": {"id": "br1", "name": "main"}
				}
			}]
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.Events.List(context.Background(), &ListEventsRequest{
		Organization: testOrg,
		Database:     "app",
		Type:         "branch.ready",
		Branch:       "main",
	}, WithStartingAfter("evt_0"), WithLimit(10))
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.HasLen, 1)
	c.Assert(got[0].ID, qt.Equals, "evt_1")
	c.Assert(got[0].Payload.Event, qt.Equals, "branch.ready")
	c.Assert(got[0].OccurredAt, qt.Equals, time.Date(2021, 1, 14, 10, 19, 23, 0, time.UTC))
	c.Assert(string(got[0].Payload.Resource), qt.JSONEquals, map[string]any{"id": "br1", "name": "main"})
}
