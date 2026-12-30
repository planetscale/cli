package planetscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestKeyspaces_ListShards(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/sharded/shards")
		c.Assert(r.URL.Query().Get("page"), qt.Equals, "2")
		c.Assert(r.URL.Query().Get("per_page"), qt.Equals, "10")

		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{
			"type": "list",
			"data": [
				{
					"id": "-80",
					"type": "VitessShard",
					"key_range": "-80",
					"override_cluster_size": "PS_20",
					"effective_cluster_size": "PS_20",
					"effective_cluster_display_name": "PS-20",
					"has_override": true,
					"active_resize": true,
					"created_at": "2026-01-10T00:00:00Z",
					"updated_at": "2026-01-10T00:00:00Z"
				},
				{
					"id": "80-",
					"type": "VitessShard",
					"key_range": "80-",
					"override_cluster_size": null,
					"effective_cluster_size": "PS_10",
					"effective_cluster_display_name": "PS-10",
					"has_override": false,
					"active_resize": false,
					"created_at": "2026-01-10T00:00:00Z",
					"updated_at": "2026-01-10T00:00:00Z"
				}
			]
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	shards, err := client.Keyspaces.ListShards(context.Background(), &ListKeyspaceShardsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		Page:         2,
		PerPage:      10,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shards, qt.HasLen, 2)
	c.Assert(shards[0].KeyRange, qt.Equals, "-80")
	c.Assert(shards[0].OverrideClusterSize, qt.IsNotNil)
	c.Assert(*shards[0].OverrideClusterSize, qt.Equals, "PS_20")
	c.Assert(shards[0].EffectiveClusterDisplayName, qt.Equals, "PS-20")
	c.Assert(shards[0].HasOverride, qt.IsTrue)
	c.Assert(shards[0].ActiveResize, qt.IsTrue)

	c.Assert(shards[1].KeyRange, qt.Equals, "80-")
	c.Assert(shards[1].OverrideClusterSize, qt.IsNil)
	c.Assert(shards[1].HasOverride, qt.IsFalse)
}

func TestKeyspaces_EnablePerShardSizing(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/sharded/shards")

		w.WriteHeader(http.StatusCreated)
		_, err := w.Write([]byte(`{
			"type": "list",
			"data": [
				{
					"id": "-80",
					"key_range": "-80",
					"override_cluster_size": null,
					"effective_cluster_size": "PS_10",
					"effective_cluster_display_name": "PS-10",
					"has_override": false,
					"active_resize": false,
					"created_at": "2026-01-10T00:00:00Z",
					"updated_at": "2026-01-10T00:00:00Z"
				}
			]
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	shards, err := client.Keyspaces.EnablePerShardSizing(context.Background(), &EnableKeyspacePerShardSizingRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(shards, qt.HasLen, 1)
	c.Assert(shards[0].KeyRange, qt.Equals, "-80")
}

func TestKeyspaces_ListShardResizes(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodGet)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/sharded/shard-resizes")
		c.Assert(r.URL.Query().Get("key_range"), qt.Equals, "-80")
		c.Assert(r.URL.Query().Get("per_page"), qt.Equals, "25")

		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{
			"type": "list",
			"data": [
				{
					"id": "resize-1",
					"type": "VitessShardResizeRequest",
					"state": "resizing",
					"key_range": "-80",
					"cluster_name": "PS_20",
					"cluster_display_name": "PS-20",
					"previous_cluster_name": "PS_10",
					"previous_cluster_display_name": "PS-10",
					"reset": false,
					"created_at": "2026-01-10T00:00:00Z",
					"updated_at": "2026-01-10T00:00:00Z"
				}
			]
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	resizes, err := client.Keyspaces.ListShardResizes(context.Background(), &ListKeyspaceShardResizesRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		KeyRange:     "-80",
		PerPage:      25,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resizes, qt.HasLen, 1)
	c.Assert(resizes[0].ID, qt.Equals, "resize-1")
	c.Assert(resizes[0].State, qt.Equals, "resizing")
	c.Assert(*resizes[0].ClusterDisplayName, qt.Equals, "PS-20")
}

func TestKeyspaces_CreateShardResize(t *testing.T) {
	c := qt.New(t)

	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/sharded/shard-resizes")
		gotBody = nil
		c.Assert(json.NewDecoder(r.Body).Decode(&gotBody), qt.IsNil)

		w.WriteHeader(http.StatusCreated)
		_, err := w.Write([]byte(`{
			"id": "resize-1",
			"state": "pending",
			"key_range": "-80",
			"cluster_name": "PS_20",
			"cluster_display_name": "PS-20",
			"previous_cluster_name": "PS_10",
			"previous_cluster_display_name": "PS-10",
			"reset": false,
			"created_at": "2026-01-10T00:00:00Z",
			"updated_at": "2026-01-10T00:00:00Z"
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	size := "PS_20"
	resize, err := client.Keyspaces.CreateShardResize(context.Background(), &CreateKeyspaceShardResizeRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		KeyRange:     "-80",
		ClusterSize:  &size,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resize.ID, qt.Equals, "resize-1")
	c.Assert(gotBody["key_range"], qt.Equals, "-80")
	c.Assert(gotBody["cluster_size"], qt.Equals, "PS_20")
	_, hasReset := gotBody["reset"]
	c.Assert(hasReset, qt.IsFalse)

	_, err = client.Keyspaces.CreateShardResize(context.Background(), &CreateKeyspaceShardResizeRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		KeyRange:     "-80",
		Reset:        true,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(gotBody["reset"], qt.Equals, true)
	_, hasClusterSize := gotBody["cluster_size"]
	c.Assert(hasClusterSize, qt.IsFalse)
}

func TestKeyspaces_GetAndCancelShardResize(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/sharded/shard-resizes/resize-1")

		state := "pending"
		if r.Method == http.MethodDelete {
			state = "canceled"
		}
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{
			"id": "resize-1",
			"state": "` + state + `",
			"key_range": "-80",
			"reset": false,
			"created_at": "2026-01-10T00:00:00Z",
			"updated_at": "2026-01-10T00:00:00Z"
		}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	got, err := client.Keyspaces.GetShardResize(context.Background(), &GetKeyspaceShardResizeRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		ID:           "resize-1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(got.State, qt.Equals, "pending")

	canceled, err := client.Keyspaces.CancelShardResize(context.Background(), &CancelKeyspaceShardResizeRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "sharded",
		ID:           "resize-1",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(canceled.State, qt.Equals, "canceled")
}
