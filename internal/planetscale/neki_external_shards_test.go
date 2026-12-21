package planetscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestNekiExternalShardsService(t *testing.T) {
	c := qt.New(t)

	var updateCalls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/organizations/acme/databases/app/branches/main/external-shards":
			c.Assert(r.URL.Query().Get("page"), qt.Equals, "2")
			c.Assert(r.URL.Query().Get("per_page"), qt.Equals, "10")
			_, _ = w.Write([]byte(`{"data":[{
				"type":"NekiExternalShard",
				"id":"ext-1",
				"name":"monolith",
				"cluster_name":"PS_10E_AWS_X86_NEKI",
				"cluster_display_name":"PS-10",
				"replicas":0,
				"read_only":false,
				"ready":true,
				"postgres_branch_connected":false,
				"primary":{"type":"NekiExternalShardDataSourceName","host":"primary.example.com","port":5432,"database":"monolith","user":"neki","ssl_mode":"require"},
				"replica":null,
				"created_at":"2026-08-04T12:00:00Z",
				"updated_at":"2026-08-04T12:00:00Z"
			}]}`))

		case r.Method == http.MethodGet && r.URL.Path == "/v1/organizations/acme/databases/app/branches/main/external-shards/ext-1":
			_, _ = w.Write([]byte(`{
				"type":"NekiExternalShard",
				"id":"ext-1",
				"name":"monolith",
				"cluster_name":"PS_10E_AWS_X86_NEKI",
				"cluster_display_name":"PS-10",
				"replicas":2,
				"read_only":true,
				"ready":true,
				"postgres_branch_connected":false,
				"primary":{"host":"primary.example.com","port":5432,"database":"monolith","user":"neki","ssl_mode":"require"},
				"replica":{"host":"replica.example.com","port":5432,"database":"monolith","user":"neki","ssl_mode":"require"},
				"created_at":"2026-08-04T12:00:00Z",
				"updated_at":"2026-08-05T12:00:00Z"
			}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/organizations/acme/databases/app/branches/main/external-shards":
			var body map[string]interface{}
			c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
			if _, hasPG := body["postgres_branch"]; hasPG {
				c.Assert(body, qt.DeepEquals, map[string]interface{}{
					"name":              "pg-source",
					"postgres_branch":   "branch-123",
					"postgres_database": "appdb",
				})
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{
					"id":"ext-2",
					"name":"pg-source",
					"cluster_name":"PS_10E_AWS_X86_NEKI",
					"cluster_display_name":"PS-10",
					"replicas":0,
					"read_only":false,
					"ready":false,
					"postgres_branch_connected":true,
					"primary":{"host":"pg.example.com","port":5432,"database":"appdb","user":"role.branch-123","ssl_mode":"require"},
					"replica":null,
					"created_at":"2026-08-04T12:00:00Z",
					"updated_at":"2026-08-04T12:00:00Z"
				}`))
				return
			}

			c.Assert(body, qt.DeepEquals, map[string]interface{}{
				"name":         "monolith",
				"read_only":    true,
				"replicas":     float64(2),
				"cluster_size": "PS_40E_AWS_X86_NEKI",
				"primary": map[string]interface{}{
					"host":     "primary.example.com",
					"port":     float64(5432),
					"database": "monolith",
					"user":     "neki",
					"password": "secret",
				},
			})
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id":"ext-1",
				"name":"monolith",
				"cluster_name":"PS_40E_AWS_X86_NEKI",
				"cluster_display_name":"PS-40",
				"replicas":2,
				"read_only":true,
				"ready":false,
				"postgres_branch_connected":false,
				"primary":{"host":"primary.example.com","port":5432,"database":"monolith","user":"neki","ssl_mode":"require"},
				"replica":null,
				"created_at":"2026-08-04T12:00:00Z",
				"updated_at":"2026-08-04T12:00:00Z"
			}`))

		case r.Method == http.MethodPatch && r.URL.Path == "/v1/organizations/acme/databases/app/branches/main/external-shards/ext-1":
			updateCalls++
			var body map[string]interface{}
			c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
			if updateCalls == 1 {
				c.Assert(body, qt.DeepEquals, map[string]interface{}{
					"cluster_size": "PS_40E_AWS_X86_NEKI",
					"replicas":     float64(2),
					"primary": map[string]interface{}{
						"password": "rotated",
					},
				})
				_, hasReplica := body["replica"]
				c.Assert(hasReplica, qt.IsFalse)
			} else {
				replicaVal, hasReplica := body["replica"]
				c.Assert(hasReplica, qt.IsTrue)
				c.Assert(replicaVal, qt.IsNil)
			}
			_, _ = w.Write([]byte(`{
				"id":"ext-1",
				"name":"monolith",
				"cluster_name":"PS_40E_AWS_X86_NEKI",
				"cluster_display_name":"PS-40",
				"replicas":2,
				"read_only":false,
				"ready":true,
				"postgres_branch_connected":false,
				"primary":{"host":"primary.example.com","port":5432,"database":"monolith","user":"neki","ssl_mode":"require"},
				"replica":null,
				"created_at":"2026-08-04T12:00:00Z",
				"updated_at":"2026-08-05T12:00:00Z"
			}`))

		case r.Method == http.MethodDelete && r.URL.Path == "/v1/organizations/acme/databases/app/branches/main/external-shards/ext-1":
			w.WriteHeader(http.StatusNoContent)

		default:
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)
	ctx := context.Background()

	shards, err := client.NekiExternalShards.List(ctx, &ListNekiExternalShardsRequest{
		Organization: "acme",
		Database:     "app",
		Branch:       "main",
		Page:         2,
		PerPage:      10,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shards, qt.HasLen, 1)
	c.Assert(shards[0].ID, qt.Equals, "ext-1")
	c.Assert(shards[0].Name, qt.Equals, "monolith")
	c.Assert(shards[0].Primary.Host, qt.Equals, "primary.example.com")
	c.Assert(shards[0].Replica, qt.IsNil)

	shard, err := client.NekiExternalShards.Get(ctx, &GetNekiExternalShardRequest{
		Organization:  "acme",
		Database:      "app",
		Branch:        "main",
		ExternalShard: "ext-1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shard.ID, qt.Equals, "ext-1")
	c.Assert(shard.ReadOnly, qt.IsTrue)
	c.Assert(shard.Replica.Host, qt.Equals, "replica.example.com")

	readOnly := true
	replicas := 2
	shard, err = client.NekiExternalShards.Create(ctx, &CreateNekiExternalShardRequest{
		Organization: "acme",
		Database:     "app",
		Branch:       "main",
		Name:         "monolith",
		ReadOnly:     &readOnly,
		Replicas:     &replicas,
		ClusterSize:  "PS_40E_AWS_X86_NEKI",
		Primary: &NekiExternalShardConnection{
			Host:     "primary.example.com",
			Port:     5432,
			Database: "monolith",
			User:     "neki",
			Password: "secret",
		},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shard.ID, qt.Equals, "ext-1")
	c.Assert(shard.ClusterDisplayName, qt.Equals, "PS-40")

	shard, err = client.NekiExternalShards.Create(ctx, &CreateNekiExternalShardRequest{
		Organization:     "acme",
		Database:         "app",
		Branch:           "main",
		Name:             "pg-source",
		PostgresBranch:   "branch-123",
		PostgresDatabase: "appdb",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shard.PostgresBranchConnected, qt.IsTrue)

	size := "PS_40E_AWS_X86_NEKI"
	shard, err = client.NekiExternalShards.Update(ctx, &UpdateNekiExternalShardRequest{
		Organization:  "acme",
		Database:      "app",
		Branch:        "main",
		ExternalShard: "ext-1",
		ClusterSize:   &size,
		Replicas:      &replicas,
		Primary:       &NekiExternalShardConnection{Password: "rotated"},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shard.ClusterDisplayName, qt.Equals, "PS-40")

	shard, err = client.NekiExternalShards.Update(ctx, &UpdateNekiExternalShardRequest{
		Organization:  "acme",
		Database:      "app",
		Branch:        "main",
		ExternalShard: "ext-1",
		RemoveReplica: true,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shard.Replica, qt.IsNil)

	err = client.NekiExternalShards.Delete(ctx, &DeleteNekiExternalShardRequest{
		Organization:  "acme",
		Database:      "app",
		Branch:        "main",
		ExternalShard: "ext-1",
	})
	c.Assert(err, qt.IsNil)
}
