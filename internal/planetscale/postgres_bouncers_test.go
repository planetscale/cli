package planetscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	qt "github.com/frankban/quicktest"
)

func TestPostgresBouncers_List(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers")
		w.WriteHeader(200)
		out := `{
			"data":[{
				"id":"bouncer-1",
				"name":"read-pool",
				"sku":{"name":"PGB_10","display_name":"PS-10","cpu":"0.25","ram":268435456,"sort_order":1},
				"target":"replica",
				"replicas_per_cell":1,
				"created_at":"2021-01-14T10:19:23.000Z",
				"updated_at":"2021-01-14T10:19:23.000Z",
				"deleted_at":null,
				"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"},
				"branch":{"id":"branch-1","name":"main","created_at":"2021-01-01T00:00:00.000Z","updated_at":"2021-01-01T00:00:00.000Z","deleted_at":null},
				"parameters":[]
			}]
		}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	bouncers, err := client.PostgresBouncers.List(context.Background(), &ListPostgresBouncersRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(bouncers, qt.HasLen, 1)
	c.Assert(bouncers[0].Name, qt.Equals, "read-pool")
	c.Assert(bouncers[0].Target, qt.Equals, "replica")
	c.Assert(bouncers[0].SKU.Name, qt.Equals, "PGB_10")
	c.Assert(bouncers[0].Branch.Name, qt.Equals, "main")
}

func TestPostgresBouncers_Get(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool")
		w.WriteHeader(200)
		out := `{
			"id":"bouncer-1",
			"name":"read-pool",
			"sku":{"name":"PGB_10","display_name":"PS-10","cpu":"0.25","ram":268435456,"sort_order":1},
			"target":"replica",
			"replicas_per_cell":2,
			"replicas_per_zone":[{"zone":"us-west-2a","replicas":3},{"zone":"us-west-2c","replicas":1}],
			"created_at":"2021-01-14T10:19:23.000Z",
			"updated_at":"2021-01-14T10:19:23.000Z",
			"deleted_at":null,
			"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"},
			"branch":{"id":"branch-1","name":"main","created_at":"2021-01-01T00:00:00.000Z","updated_at":"2021-01-01T00:00:00.000Z","deleted_at":null},
			"parameters":[{"id":"p1","namespace":"pgbouncer","name":"default_pool_size","display_name":"Default pool size","category":"","description":"","parameter_type":"integer","default_value":"20","value":"50","required":false,"restart":false,"created_at":"2021-01-14T10:19:23.000Z","updated_at":"2021-01-14T10:19:23.000Z"}]
		}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	bouncer, err := client.PostgresBouncers.Get(context.Background(), &GetPostgresBouncerRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(bouncer.ReplicasPerCell, qt.Equals, 2)
	c.Assert(bouncer.ReplicasPerZone, qt.DeepEquals, &[]PostgresBouncerZoneReplicas{
		{Zone: "us-west-2a", Replicas: 3},
		{Zone: "us-west-2c", Replicas: 1},
	})
	c.Assert(bouncer.Parameters, qt.HasLen, 1)
	c.Assert(bouncer.Parameters[0].Value, qt.Equals, "50")
}

func TestPostgresBouncers_Create(t *testing.T) {
	c := qt.New(t)

	replicas := 2
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers")

		var body map[string]any
		err := json.NewDecoder(r.Body).Decode(&body)
		c.Assert(err, qt.IsNil)
		c.Assert(body["name"], qt.Equals, "read-pool")
		c.Assert(body["target"], qt.Equals, "replica")
		c.Assert(body["bouncer_size"], qt.Equals, "PGB_10")
		c.Assert(body["replicas_per_cell"], qt.Equals, float64(2))

		w.WriteHeader(200)
		out := `{
			"id":"bouncer-2",
			"name":"read-pool",
			"sku":{"name":"PGB_10","display_name":"PS-10","cpu":"0.25","ram":268435456,"sort_order":1},
			"target":"replica",
			"replicas_per_cell":2,
			"created_at":"2021-01-14T10:19:23.000Z",
			"updated_at":"2021-01-14T10:19:23.000Z",
			"deleted_at":null,
			"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"},
			"branch":{"id":"branch-1","name":"main","created_at":"2021-01-01T00:00:00.000Z","updated_at":"2021-01-01T00:00:00.000Z","deleted_at":null},
			"parameters":[]
		}`
		_, err = w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	bouncer, err := client.PostgresBouncers.Create(context.Background(), &CreatePostgresBouncerRequest{
		Organization:    testOrg,
		Database:        "my-db",
		Branch:          "main",
		Name:            "read-pool",
		Target:          "replica",
		BouncerSize:     "PGB_10",
		ReplicasPerCell: &replicas,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(bouncer.ID, qt.Equals, "bouncer-2")
	c.Assert(bouncer.CreatedAt.Equal(time.Date(2021, time.January, 14, 10, 19, 23, 0, time.UTC)), qt.IsTrue)
}

func TestPostgresBouncers_Delete(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool")
		w.WriteHeader(204)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	err = client.PostgresBouncers.Delete(context.Background(), &DeletePostgresBouncerRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
	})
	c.Assert(err, qt.IsNil)
}

func TestPostgresBouncers_ListResizes(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool/resizes")
		w.WriteHeader(200)
		out := `{
			"data":[{
				"id":"resize-1",
				"state":"pending",
				"replicas_per_cell":2,
				"target":"replica",
				"parameters":{},
				"previous_replicas_per_cell":1,
				"previous_target":"replica",
				"previous_parameters":{},
				"started_at":null,
				"completed_at":null,
				"created_at":"2021-01-14T10:19:23.000Z",
				"updated_at":"2021-01-14T10:19:23.000Z",
				"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"},
				"bouncer":{"id":"bouncer-1","name":"read-pool","created_at":"2021-01-01T00:00:00.000Z","updated_at":"2021-01-01T00:00:00.000Z","deleted_at":null},
				"sku":{"name":"PGB_10","display_name":"PS-10","cpu":"0.25","ram":268435456,"sort_order":1},
				"previous_sku":{"name":"PGB_5","display_name":"PS-5","cpu":"0.125","ram":134217728,"sort_order":0}
			}]
		}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	resizes, err := client.PostgresBouncers.ListResizes(context.Background(), &ListPostgresBouncerResizesRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resizes, qt.HasLen, 1)
	c.Assert(resizes[0].ID, qt.Equals, "resize-1")
	c.Assert(resizes[0].State, qt.Equals, PostgresBouncerResizeStatePending)
	c.Assert(resizes[0].SKU.Name, qt.Equals, "PGB_10")
	c.Assert(resizes[0].Finished(), qt.IsFalse)
}

func TestPostgresBouncers_Resize(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool/resizes")
		var body map[string]any
		c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
		c.Assert(body["bouncer_size"], qt.Equals, "PGB_10")
		c.Assert(body["target"], qt.Equals, "replica")
		w.WriteHeader(200)
		out := `{
			"id":"resize-1",
			"state":"pending",
			"replicas_per_cell":1,
			"replicas_per_zone":[{"zone":"us-west-2a","replicas":3}],
			"target":"replica",
			"parameters":{},
			"previous_replicas_per_cell":1,
			"previous_replicas_per_zone":[{"zone":"us-west-2b","replicas":2}],
			"previous_target":"replica",
			"previous_parameters":{},
			"started_at":null,
			"completed_at":null,
			"created_at":"2021-01-14T10:19:23.000Z",
			"updated_at":"2021-01-14T10:19:23.000Z",
			"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"},
			"bouncer":{"id":"bouncer-1","name":"read-pool","created_at":"2021-01-01T00:00:00.000Z","updated_at":"2021-01-01T00:00:00.000Z","deleted_at":null},
			"sku":{"name":"PGB_10","display_name":"PS-10","cpu":"0.25","ram":268435456,"sort_order":1},
			"previous_sku":{"name":"PGB_5","display_name":"PS-5","cpu":"0.125","ram":134217728,"sort_order":0}
		}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	resize, err := client.PostgresBouncers.Resize(context.Background(), &ResizePostgresBouncerRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
		BouncerSize:  "PGB_10",
		Target:       "replica",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resize.ID, qt.Equals, "resize-1")
	c.Assert(resize.State, qt.Equals, PostgresBouncerResizeStatePending)
	c.Assert(resize.ReplicasPerZone, qt.DeepEquals, &[]PostgresBouncerZoneReplicas{{Zone: "us-west-2a", Replicas: 3}})
	c.Assert(resize.PreviousReplicasPerZone, qt.DeepEquals, &[]PostgresBouncerZoneReplicas{{Zone: "us-west-2b", Replicas: 2}})
}

func TestPostgresBouncers_CancelResizes(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool/resizes")
		w.WriteHeader(204)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	err = client.PostgresBouncers.CancelResizes(context.Background(), &CancelPostgresBouncerResizesRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
	})
	c.Assert(err, qt.IsNil)
}

func TestPostgresBouncerResizeRequest_Finished(t *testing.T) {
	c := qt.New(t)
	c.Assert((&PostgresBouncerResizeRequest{State: PostgresBouncerResizeStatePending}).Finished(), qt.IsFalse)
	c.Assert((&PostgresBouncerResizeRequest{State: PostgresBouncerResizeStateResizing}).Finished(), qt.IsFalse)
	c.Assert((&PostgresBouncerResizeRequest{State: PostgresBouncerResizeStateCompleted}).Finished(), qt.IsTrue)
	c.Assert((&PostgresBouncerResizeRequest{State: PostgresBouncerResizeStateCanceled}).Finished(), qt.IsTrue)
}

func TestPostgresBouncers_Resize_NoChange(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)
		w.WriteHeader(204)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	resize, err := client.PostgresBouncers.Resize(context.Background(), &ResizePostgresBouncerRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
		BouncerSize:  "PGB_10",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resize, qt.IsNil)
}

const testRestartJSON = `{
	"id":"restart-1",
	"state":"running",
	"target":"local",
	"bouncer":"primary",
	"started_at":"2021-01-14T10:19:24.000Z",
	"completed_at":null,
	"created_at":"2021-01-14T10:19:23.000Z",
	"updated_at":"2021-01-14T10:19:24.000Z",
	"actor":{"id":"user-1","display_name":"Alice","avatar_url":"https://example.com/a.png"}
}`

func TestPostgresBouncers_CreateRestart(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/primary/restarts")
		w.WriteHeader(201)
		_, err := w.Write([]byte(testRestartJSON))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	restart, err := client.PostgresBouncers.CreateRestart(context.Background(), &CreatePostgresBouncerRestartRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      PostgresBouncerLocalName,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(restart.ID, qt.Equals, "restart-1")
	c.Assert(restart.State, qt.Equals, PostgresBouncerRestartStateRunning)
	c.Assert(restart.Target, qt.Equals, "local")
	c.Assert(restart.Bouncer, qt.Equals, "primary")
	c.Assert(restart.Actor.Name, qt.Equals, "Alice")
	c.Assert(restart.StartedAt, qt.IsNotNil)
	c.Assert(restart.CompletedAt, qt.IsNil)
}

func TestPostgresBouncers_ListRestarts(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool/restarts")
		c.Assert(r.URL.Query().Get("per_page"), qt.Equals, "1")
		w.WriteHeader(200)
		_, err := w.Write([]byte(`{"data":[` + testRestartJSON + `]}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	restarts, err := client.PostgresBouncers.ListRestarts(context.Background(), &ListPostgresBouncerRestartsRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
	}, WithPerPage(1))
	c.Assert(err, qt.IsNil)
	c.Assert(restarts, qt.HasLen, 1)
	c.Assert(restarts[0].ID, qt.Equals, "restart-1")
}

func TestPostgresBouncers_GetRestart(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/my-org/databases/my-db/branches/main/bouncers/read-pool/restarts/restart-1")
		w.WriteHeader(200)
		_, err := w.Write([]byte(testRestartJSON))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	restart, err := client.PostgresBouncers.GetRestart(context.Background(), &GetPostgresBouncerRestartRequest{
		Organization: testOrg,
		Database:     "my-db",
		Branch:       "main",
		Bouncer:      "read-pool",
		ID:           "restart-1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(restart.ID, qt.Equals, "restart-1")
}

func TestPostgresBouncerRestart_Finished(t *testing.T) {
	c := qt.New(t)
	c.Assert((&PostgresBouncerRestart{State: PostgresBouncerRestartStatePending}).Finished(), qt.IsFalse)
	c.Assert((&PostgresBouncerRestart{State: PostgresBouncerRestartStateRunning}).Finished(), qt.IsFalse)
	c.Assert((&PostgresBouncerRestart{State: PostgresBouncerRestartStateSucceeded}).Finished(), qt.IsTrue)
	c.Assert((&PostgresBouncerRestart{State: PostgresBouncerRestartStateFailed}).Finished(), qt.IsTrue)
	c.Assert((&PostgresBouncerRestart{State: PostgresBouncerRestartStateCanceled}).Finished(), qt.IsTrue)
}

func TestPostgresBouncers_ReplicasPerZoneRequestBody(t *testing.T) {
	entries := []PostgresBouncerZoneReplicas{{Zone: "us-west-2a", Replicas: 3}, {Zone: "us-west-2c", Replicas: 1}}

	tests := []struct {
		name       string
		value      *[]PostgresBouncerZoneReplicas
		want       string
		wantAbsent bool
	}{
		{name: "entries", value: &entries, want: `[{"zone":"us-west-2a","replicas":3},{"zone":"us-west-2c","replicas":1}]`},
		{name: "clear", value: &[]PostgresBouncerZoneReplicas{}, want: `[]`},
		{name: "unset", value: nil, wantAbsent: true},
	}

	for _, tt := range tests {
		for _, kind := range []string{"create", "resize"} {
			t.Run(tt.name+"/"+kind, func(t *testing.T) {
				c := qt.New(t)

				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]json.RawMessage
					c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
					raw, ok := body["replicas_per_zone"]
					if tt.wantAbsent {
						c.Assert(ok, qt.IsFalse)
					} else {
						c.Assert(string(raw), qt.Equals, tt.want)
					}
					w.WriteHeader(200)
					_, err := w.Write([]byte(`{"id":"x"}`))
					c.Assert(err, qt.IsNil)
				}))
				defer ts.Close()

				client, err := NewClient(WithBaseURL(ts.URL))
				c.Assert(err, qt.IsNil)

				ctx := t.Context()
				if kind == "create" {
					_, err = client.PostgresBouncers.Create(ctx, &CreatePostgresBouncerRequest{
						Organization: testOrg, Database: "my-db", Branch: "main", Target: "replica",
						ReplicasPerZone: tt.value,
					})
				} else {
					_, err = client.PostgresBouncers.Resize(ctx, &ResizePostgresBouncerRequest{
						Organization: testOrg, Database: "my-db", Branch: "main", Bouncer: "read-pool",
						ReplicasPerZone: tt.value,
					})
				}
				c.Assert(err, qt.IsNil)
			})
		}
	}
}

// The CLI prints these structs back out as JSON, so an empty list from the
// API has to stay distinct from a missing key.
func TestPostgresBouncers_ReplicasPerZoneEmptyVsAbsent(t *testing.T) {
	tests := []struct {
		name  string
		field string
		new   func() any
	}{
		{name: "bouncer", field: "replicas_per_zone", new: func() any { return &PostgresBouncer{} }},
		{name: "resize", field: "replicas_per_zone", new: func() any { return &PostgresBouncerResizeRequest{} }},
		{name: "resize previous", field: "previous_replicas_per_zone", new: func() any { return &PostgresBouncerResizeRequest{} }},
		{name: "infra", field: "replicas_per_zone", new: func() any { return &PostgresInfraBouncer{} }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			for in, want := range map[string]string{`{"` + tt.field + `":[]}`: "[]", `{}`: ""} {
				v := tt.new()
				c.Assert(json.Unmarshal([]byte(in), v), qt.IsNil)
				out, err := json.Marshal(v)
				c.Assert(err, qt.IsNil)

				var printed map[string]json.RawMessage
				c.Assert(json.Unmarshal(out, &printed), qt.IsNil)
				c.Assert(string(printed[tt.field]), qt.Equals, want, qt.Commentf("input %s", in))
			}
		})
	}
}
