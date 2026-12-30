package planetscale

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestKeyspaces_List(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"list","current_page":1,"next_page":null,"next_page_url":null,"prev_page":null,"prev_page_url":null,"data":[{"id":"thisisanid","type":"Keyspace","name":"planetscale","shards":2,"sharded":true,"created_at":"2022-01-14T15:39:28.394Z","updated_at":"2021-12-20T21:11:07.697Z"}]}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	keyspaces, err := client.Keyspaces.List(ctx, &ListKeyspacesRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
	})

	wantID := "thisisanid"

	c.Assert(err, qt.IsNil)
	c.Assert(len(keyspaces), qt.Equals, 1)
	c.Assert(keyspaces[0].ID, qt.Equals, wantID)
	c.Assert(keyspaces[0].Sharded, qt.Equals, true)
	c.Assert(keyspaces[0].Shards, qt.Equals, 2)
}

func TestKeyspaces_Get(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","shards":2,"sharded":true,"rdonly_replicas":4,"created_at":"2022-01-14T15:39:28.394Z","updated_at":"2021-12-20T21:11:07.697Z"}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	keyspace, err := client.Keyspaces.Get(ctx, &GetKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	wantID := "thisisanid"

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.ID, qt.Equals, wantID)
	c.Assert(keyspace.Sharded, qt.Equals, true)
	c.Assert(keyspace.Shards, qt.Equals, 2)
	c.Assert(keyspace.ReadOnlyReplicas, qt.Equals, uint64(4))
}

func TestKeyspaces_GetFull(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.URL.Query().Get("full"), qt.Equals, "true")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{
			"id": "thisisanid",
			"name": "main",
			"read_only_regions": [{
				"region": "us-west",
				"cluster_name": "PS_20",
				"cluster_display_name": "PS-20",
				"replicas": 2
			}]
		}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	keyspace, err := client.Keyspaces.Get(context.Background(), &GetKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "main",
		Full:         true,
	})

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.ReadOnlyRegions, qt.DeepEquals, []*ReadOnlyRegionKeyspace{{
		Region:             "us-west",
		ClusterName:        "PS_20",
		ClusterDisplayName: "PS-20",
		Replicas:           2,
	}})
}

func TestKeyspaces_UpdateReadOnlyRegions(t *testing.T) {
	c := qt.New(t)
	clusterSize := "PS_20"
	replicas := 2

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPut)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/main/read-only-regions")

		var body struct {
			ReadOnlyRegions []*ReadOnlyRegionKeyspaceConfig `json:"read_only_regions"`
		}
		c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
		c.Assert(body.ReadOnlyRegions, qt.DeepEquals, []*ReadOnlyRegionKeyspaceConfig{
			{Region: "us-west", ClusterSize: &clusterSize, Replicas: &replicas},
			{Region: "eu-west"},
		})

		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`[{
			"region": "us-west",
			"cluster_name": "PS_20",
			"cluster_display_name": "PS-20",
			"replicas": 2
		}]`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	regions, err := client.Keyspaces.UpdateReadOnlyRegions(context.Background(), &UpdateReadOnlyRegionsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "main",
		ReadOnlyRegions: []*ReadOnlyRegionKeyspaceConfig{
			{Region: "us-west", ClusterSize: &clusterSize, Replicas: &replicas},
			{Region: "eu-west"},
		},
	})

	c.Assert(err, qt.IsNil)
	c.Assert(regions, qt.DeepEquals, []*ReadOnlyRegionKeyspace{{
		Region:             "us-west",
		ClusterName:        "PS_20",
		ClusterDisplayName: "PS-20",
		Replicas:           2,
	}})
}

func TestKeyspaces_UpdateReadOnlyRegionStorage(t *testing.T) {
	c := qt.New(t)
	iops := int64(6000)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/main/read-only-regions/us-west")

		body, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		c.Assert(string(body), qt.JSONEquals, map[string]any{
			"storage": map[string]any{"storage_iops": 6000, "storage_throughput_mibs": nil},
		})

		_, err = w.Write([]byte(`{"region":"us-west","replicas":2,"storage":{"storage_bytes":107374182400,"io_configurable":true,"io_unavailable_reason":null,"storage_iops":6000,"storage_throughput_mibs":125,"max_storage_iops":10000}}`))
		c.Assert(err, qt.IsNil)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	region, err := client.Keyspaces.UpdateReadOnlyRegionStorage(context.Background(), &UpdateReadOnlyRegionStorageRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "main",
		Region:       "us-west",
		Storage:      &KeyspaceStorageUpdate{StorageIOPS: &iops, ResetStorageThroughputMiBs: true},
	})

	c.Assert(err, qt.IsNil)
	c.Assert(region.Region, qt.Equals, "us-west")
	c.Assert(region.Storage.StorageBytes, qt.Equals, int64(107374182400))
	c.Assert(*region.Storage.StorageIOPS, qt.Equals, int64(6000))
	c.Assert(*region.Storage.StorageThroughputMiBs, qt.Equals, int64(125))
}

func TestKeyspaces_Create(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","shards":2,"sharded":true,"created_at":"2022-01-14T15:39:28.394Z","updated_at":"2021-12-20T21:11:07.697Z"}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodPost)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	keyspace, err := client.Keyspaces.Create(ctx, &CreateKeyspaceRequest{
		Organization:  "foo",
		Database:      "bar",
		Branch:        "baz",
		Name:          "qux",
		ClusterSize:   "small",
		ExtraReplicas: 3,
		Shards:        2,
	})

	wantID := "thisisanid"

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.ID, qt.Equals, wantID)
	c.Assert(keyspace.Sharded, qt.Equals, true)
	c.Assert(keyspace.Shards, qt.Equals, 2)
}

func TestKeyspaces_CreateExternal(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/external")
		var body map[string]any
		c.Assert(json.NewDecoder(r.Body).Decode(&body), qt.IsNil)
		c.Assert(body["name"], qt.Equals, "commerce")
		c.Assert(body["cluster_size"], qt.Equals, "PS_10")
		ds := body["external_datasource"].(map[string]any)
		c.Assert(ds["hostname"], qt.Equals, "db.example.com")
		c.Assert(ds["database_name"], qt.Equals, "commerce")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"id":"thisisanid","name":"commerce","external":true,"cluster_name":"PS_10"}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	keyspace, err := client.Keyspaces.CreateExternal(context.Background(), &CreateExternalKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Name:         "commerce",
		ClusterSize:  "PS_10",
		ExternalDatasource: ExternalDatasource{
			Hostname:     "db.example.com",
			DatabaseName: "commerce",
			Username:     "import",
			Password:     "secret",
			Port:         3306,
			SSLMode:      "required",
		},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.ID, qt.Equals, "thisisanid")
	c.Assert(keyspace.External, qt.IsTrue)
}

func TestKeyspaces_LintExternal(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPost)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/external/lint")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"can_connect":true,"total_storage_bytes":100}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	resp, err := client.Keyspaces.LintExternal(context.Background(), &LintExternalKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		ExternalDatasource: ExternalDatasource{
			Hostname:     "db.example.com",
			DatabaseName: "commerce",
			Username:     "import",
		},
	})
	c.Assert(err, qt.IsNil)
	c.Assert(resp.CanConnect, qt.IsTrue)
	c.Assert(resp.TotalStorageBytes, qt.Equals, int64(100))
}

func TestKeyspaces_Delete(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
		c.Assert(r.URL.Path, qt.Equals, "/v1/organizations/foo/databases/bar/branches/baz/keyspaces/qux")
		w.WriteHeader(http.StatusNoContent)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	kdr, err := client.Keyspaces.Delete(context.Background(), &DeleteKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(kdr, qt.IsNil)
}

func TestKeyspaces_DeleteRequestsApproval(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, err := w.Write([]byte(`{"id":"request-id"}`))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	kdr, err := client.Keyspaces.Delete(context.Background(), &DeleteKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})
	c.Assert(err, qt.IsNil)
	c.Assert(kdr.ID, qt.Equals, "request-id")
}

func TestKeyspaces_VSchema(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"raw":"{\"sharded\":true,\"tables\":{}}","html":"<div>\"sharded\":true,\"tables\":{}</div>"}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	vSchema, err := client.Keyspaces.VSchema(ctx, &GetKeyspaceVSchemaRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	wantRaw := "{\"sharded\":true,\"tables\":{}}"
	wantHTML := "<div>\"sharded\":true,\"tables\":{}</div>"

	c.Assert(err, qt.IsNil)
	c.Assert(vSchema.Raw, qt.Equals, wantRaw)
	c.Assert(vSchema.HTML, qt.Equals, wantHTML)
}

func TestKeyspaces_UpdateVSchema(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"raw":"{\"sharded\":true,\"tables\":{}}","html":"<div>\"sharded\":true,\"tables\":{}</div>"}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodPatch)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	vSchema, err := client.Keyspaces.UpdateVSchema(ctx, &UpdateKeyspaceVSchemaRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
		VSchema:      "{\"sharded\":true,\"tables\":{}}",
	})

	wantRaw := "{\"sharded\":true,\"tables\":{}}"
	wantHTML := "<div>\"sharded\":true,\"tables\":{}</div>"

	c.Assert(err, qt.IsNil)
	c.Assert(vSchema.Raw, qt.Equals, wantRaw)
	c.Assert(vSchema.HTML, qt.Equals, wantHTML)
}

func TestKeyspaces_Resize(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"id":"thisisanid","type":"KeyspaceResizeRequest","state":"pending","started_at":"2024-06-25T18:03:09.459Z","completed_at":"2024-06-25T18:04:06.228Z","created_at":"2024-06-25T18:03:09.439Z","updated_at":"2024-06-25T18:04:06.238Z","actor":{"id":"actorid","type":"User","display_name":"Test User"},"cluster_name":"PS_10","extra_replicas":1,"previous_cluster_name":"PS_10","replicas":3,"previous_replicas":5,"rdonly_replicas":2,"previous_rdonly_replicas":null}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodPut)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	size := "PS_10"
	replicas := uint(3)

	krr, err := client.Keyspaces.Resize(ctx, &ResizeKeyspaceRequest{
		Organization:  "foo",
		Database:      "bar",
		Branch:        "baz",
		Keyspace:      "qux",
		ClusterSize:   &size,
		ExtraReplicas: &replicas,
	})

	wantID := "thisisanid"

	c.Assert(err, qt.IsNil)
	c.Assert(krr.ID, qt.Equals, wantID)
	c.Assert(krr.ExtraReplicas, qt.Equals, uint(1))
	c.Assert(krr.Replicas, qt.Equals, uint(3))
	c.Assert(krr.PreviousReplicas, qt.Equals, uint(5))
	c.Assert(krr.ClusterSize, qt.Equals, "PS_10")
	c.Assert(krr.PreviousClusterSize, qt.Equals, "PS_10")
	c.Assert(krr.ReadOnlyReplicas, qt.IsNotNil)
	c.Assert(*krr.ReadOnlyReplicas, qt.Equals, uint(2))
	c.Assert(krr.PreviousReadOnlyReplicas, qt.Equals, uint(0))
}

func TestKeyspaces_CancelResize(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
		c.Assert(r.Method, qt.Equals, http.MethodDelete)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	err = client.Keyspaces.CancelResize(ctx, &CancelKeyspaceResizeRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	c.Assert(err, qt.IsNil)
}

func TestKeyspaces_ResizeStatus(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"list","current_page":1,"next_page":null,"next_page_url":null,"prev_page":null,"prev_page_url":null,"data":[{"id":"thisisanid","type":"KeyspaceResizeRequest","state":"completed","started_at":"2024-06-25T18:03:09.459Z","completed_at":"2024-06-25T18:04:06.228Z","created_at":"2024-06-25T18:03:09.439Z","updated_at":"2024-06-25T18:04:06.238Z","actor":{"id":"thisisanid","type":"User","display_name":"Test User"},"cluster_name":"PS_10","extra_replicas":0,"previous_cluster_name":"PS_10","replicas":2,"previous_replicas":5,"rdonly_replicas":null,"previous_rdonly_replicas":3}]}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodGet)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	krr, err := client.Keyspaces.ResizeStatus(ctx, &KeyspaceResizeStatusRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	wantID := "thisisanid"

	c.Assert(err, qt.IsNil)
	c.Assert(krr.ID, qt.Equals, wantID)
	c.Assert(krr.ExtraReplicas, qt.Equals, uint(0))
	c.Assert(krr.Replicas, qt.Equals, uint(2))
	c.Assert(krr.PreviousReplicas, qt.Equals, uint(5))
	c.Assert(krr.ClusterSize, qt.Equals, "PS_10")
	c.Assert(krr.PreviousClusterSize, qt.Equals, "PS_10")
	c.Assert(krr.ReadOnlyReplicas, qt.IsNil)
	c.Assert(krr.PreviousReadOnlyReplicas, qt.Equals, uint(3))
}

func TestKeyspaces_ResizeStatusEmpty(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"list","current_page":1,"next_page":null,"next_page_url":null,"prev_page":null,"prev_page_url":null,"data":[]}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodGet)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	krr, err := client.Keyspaces.ResizeStatus(ctx, &KeyspaceResizeStatusRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	wantError := &Error{
		msg:  "Not Found",
		Code: ErrNotFound,
	}

	c.Assert(krr, qt.IsNil)
	c.Assert(err.Error(), qt.Equals, wantError.Error())
}

func TestKeyspaces_RolloutStatus(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"BranchInfrastructureKeyspace","state":"complete","name":"qux","shards":[{"type":"BranchInfrastructureKeyspaceShard","state":"complete","last_rollout_started_at":"2025-01-17T18:27:25.027Z","last_rollout_finished_at":"2025-01-17T18:28:25.027Z","name":"-80"},{"type":"BranchInfrastructureKeyspaceShard","state":"complete","last_rollout_started_at":"2025-01-17T18:28:25.033Z","last_rollout_finished_at":"2025-01-17T18:29:25.033Z","name":"80-"}]}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodGet)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	krr, err := client.Keyspaces.RolloutStatus(ctx, &KeyspaceRolloutStatusRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	c.Assert(err, qt.IsNil)
	c.Assert(krr.Name, qt.Equals, "qux")
	c.Assert(krr.State, qt.Equals, "complete")
	c.Assert(len(krr.Shards), qt.Equals, int(2))
	c.Assert(krr.Shards[0].Name, qt.Equals, "-80")
	c.Assert(krr.Shards[0].State, qt.Equals, "complete")
	c.Assert(krr.Shards[1].Name, qt.Equals, "80-")
	c.Assert(krr.Shards[1].State, qt.Equals, "complete")
}

func TestKeyspaces_UpdateSettings(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","shards":2,"sharded":true,"created_at":"2022-01-14T15:39:28.394Z","updated_at":"2021-12-20T21:11:07.697Z","vreplication_flags":{"optimize_inserts":true,"allow_no_blob_binlog_row_image":true,"vplayer_batching":true},"replication_durability_constraints":{"strategy":"maximum"}}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
		c.Assert(r.Method, qt.Equals, http.MethodPatch)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()

	keyspace, err := client.Keyspaces.UpdateSettings(ctx, &UpdateKeyspaceSettingsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
		VReplicationFlags: &VReplicationFlags{
			OptimizeInserts:           true,
			AllowNoBlobBinlogRowImage: true,
			VPlayerBatching:           true,
		},
		ReplicationDurabilityConstraints: &ReplicationDurabilityConstraints{
			Strategy: "maximum",
		},
	})

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.ID, qt.Equals, "thisisanid")
	c.Assert(keyspace.Sharded, qt.Equals, true)
	c.Assert(keyspace.Shards, qt.Equals, 2)
	c.Assert(keyspace.VReplicationFlags.OptimizeInserts, qt.Equals, true)
	c.Assert(keyspace.VReplicationFlags.AllowNoBlobBinlogRowImage, qt.Equals, true)
	c.Assert(keyspace.VReplicationFlags.VPlayerBatching, qt.Equals, true)
	c.Assert(keyspace.ReplicationDurabilityConstraints.Strategy, qt.Equals, "maximum")
}

func TestKeyspaces_UpdateSettingsMaxRollout(t *testing.T) {
	c := qt.New(t)

	var body string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)

		raw, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		body = string(raw)

		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","max_rollout":8}`
		_, err = w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()
	maxRollout := 8

	keyspace, err := client.Keyspaces.UpdateSettings(ctx, &UpdateKeyspaceSettingsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
		MaxRollout:   &maxRollout,
	})

	c.Assert(err, qt.IsNil)
	c.Assert(strings.TrimSpace(body), qt.Equals, `{"max_rollout":8}`)
	c.Assert(keyspace.MaxRollout, qt.Not(qt.IsNil))
	c.Assert(*keyspace.MaxRollout, qt.Equals, 8)
}

func TestKeyspaces_UpdateSettingsStorage(t *testing.T) {
	c := qt.New(t)

	var body string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)

		raw, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		body = string(raw)

		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","storage":{"storage_bytes":214748364800,"max_storage_bytes":4398046511104,"disk_scaling_strategy":"shrink"}}`
		_, err = w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()
	strategy := "shrink"
	storageBytes := int64(214748364800)

	keyspace, err := client.Keyspaces.UpdateSettings(ctx, &UpdateKeyspaceSettingsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
		Storage: &KeyspaceStorageUpdate{
			DiskScalingStrategy: &strategy,
			StorageBytes:        &storageBytes,
		},
	})

	c.Assert(err, qt.IsNil)
	c.Assert(strings.TrimSpace(body), qt.Equals, `{"storage":{"disk_scaling_strategy":"shrink","storage_bytes":214748364800}}`)
	c.Assert(keyspace.Storage, qt.Not(qt.IsNil))
	c.Assert(keyspace.Storage.DiskScalingStrategy, qt.Equals, "shrink")
	c.Assert(keyspace.Storage.StorageBytes, qt.Equals, int64(214748364800))
	c.Assert(keyspace.Storage.MaxStorageBytes, qt.Equals, int64(4398046511104))
}

func TestKeyspaces_UpdateSettingsStorageIO(t *testing.T) {
	c := qt.New(t)

	var body string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Assert(r.Method, qt.Equals, http.MethodPatch)

		raw, err := io.ReadAll(r.Body)
		c.Assert(err, qt.IsNil)
		body = string(raw)

		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","storage":{"storage_bytes":107374182400,"max_storage_bytes":4398046511104,"disk_scaling_strategy":"grow","io_configurable":true,"storage_iops":6000,"storage_throughput_mibs":500,"max_storage_iops":10000},"rdonly_storage":{"io_configurable":true,"io_unavailable_reason":null,"storage_iops":8000,"storage_throughput_mibs":750,"max_storage_iops":10000}}`
		_, err = w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	ctx := context.Background()
	iops := int64(6000)
	throughput := int64(500)
	rdonlyIOPS := int64(8000)

	keyspace, err := client.Keyspaces.UpdateSettings(ctx, &UpdateKeyspaceSettingsRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
		Storage: &KeyspaceStorageUpdate{
			StorageIOPS:           &iops,
			StorageThroughputMiBs: &throughput,
		},
		RdonlyStorage: &KeyspaceStorageUpdate{
			StorageIOPS:                &rdonlyIOPS,
			ResetStorageThroughputMiBs: true,
		},
	})

	c.Assert(err, qt.IsNil)
	c.Assert(strings.TrimSpace(body), qt.Equals, `{"storage":{"storage_iops":6000,"storage_throughput_mibs":500},"rdonly_storage":{"storage_iops":8000,"storage_throughput_mibs":null}}`)
	c.Assert(keyspace.Storage, qt.Not(qt.IsNil))
	c.Assert(*keyspace.Storage.IOConfigurable, qt.IsTrue)
	c.Assert(*keyspace.Storage.StorageIOPS, qt.Equals, int64(6000))
	c.Assert(*keyspace.Storage.StorageThroughputMiBs, qt.Equals, int64(500))
	c.Assert(*keyspace.Storage.MaxStorageIOPS, qt.Equals, int64(10000))
	c.Assert(keyspace.RdonlyStorage, qt.Not(qt.IsNil))
	c.Assert(*keyspace.RdonlyStorage.StorageIOPS, qt.Equals, int64(8000))
	c.Assert(*keyspace.RdonlyStorage.StorageThroughputMiBs, qt.Equals, int64(750))
}

func TestKeyspaces_GetStorageIONotConfigurable(t *testing.T) {
	c := qt.New(t)

	// Keyspaces that cannot configure IOPS still report the storage class
	// default, with a null maximum.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","storage":{"disk_scaling_strategy":"grow","io_configurable":false,"io_unavailable_reason":"IOPS and throughput settings are only available on AWS","storage_iops":3000,"storage_throughput_mibs":125,"max_storage_iops":null}}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	keyspace, err := client.Keyspaces.Get(context.Background(), &GetKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.Storage, qt.Not(qt.IsNil))
	c.Assert(*keyspace.Storage.IOConfigurable, qt.IsFalse)
	c.Assert(*keyspace.Storage.IOUnavailableReason, qt.Equals, "IOPS and throughput settings are only available on AWS")
	c.Assert(*keyspace.Storage.StorageIOPS, qt.Equals, int64(3000))
	c.Assert(*keyspace.Storage.StorageThroughputMiBs, qt.Equals, int64(125))
	c.Assert(keyspace.Storage.MaxStorageIOPS, qt.IsNil)
}

func TestKeyspaces_GetStorageIODisabled(t *testing.T) {
	c := qt.New(t)

	// The API leaves the fields out when configurable disk I/O is not enabled
	// for the organization.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		out := `{"type":"Keyspace","id":"thisisanid","name":"planetscale","storage":{"disk_scaling_strategy":"grow"}}`
		_, err := w.Write([]byte(out))
		c.Assert(err, qt.IsNil)
	}))

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	keyspace, err := client.Keyspaces.Get(context.Background(), &GetKeyspaceRequest{
		Organization: "foo",
		Database:     "bar",
		Branch:       "baz",
		Keyspace:     "qux",
	})

	c.Assert(err, qt.IsNil)
	c.Assert(keyspace.Storage, qt.Not(qt.IsNil))
	c.Assert(keyspace.Storage.IOConfigurable, qt.IsNil)
	c.Assert(keyspace.Storage.StorageIOPS, qt.IsNil)
	c.Assert(keyspace.Storage.StorageThroughputMiBs, qt.IsNil)
	c.Assert(keyspace.Storage.MaxStorageIOPS, qt.IsNil)
}

func TestKeyspaceStorageUpdate_MarshalJSON(t *testing.T) {
	iops := int64(6000)
	throughput := int64(500)
	strategy := "grow"

	tests := []struct {
		name    string
		update  KeyspaceStorageUpdate
		want    string
		wantErr string
	}{
		{
			name:   "empty",
			update: KeyspaceStorageUpdate{},
			want:   `{}`,
		},
		{
			name:   "values",
			update: KeyspaceStorageUpdate{StorageIOPS: &iops, StorageThroughputMiBs: &throughput},
			want:   `{"storage_iops":6000,"storage_throughput_mibs":500}`,
		},
		{
			name:   "reset iops",
			update: KeyspaceStorageUpdate{ResetStorageIOPS: true},
			want:   `{"storage_iops":null}`,
		},
		{
			name:   "reset throughput",
			update: KeyspaceStorageUpdate{ResetStorageThroughputMiBs: true},
			want:   `{"storage_throughput_mibs":null}`,
		},
		{
			name:   "reset iops and set throughput and strategy",
			update: KeyspaceStorageUpdate{DiskScalingStrategy: &strategy, ResetStorageIOPS: true, StorageThroughputMiBs: &throughput},
			want:   `{"disk_scaling_strategy":"grow","storage_iops":null,"storage_throughput_mibs":500}`,
		},
		{
			name:    "set and reset iops",
			update:  KeyspaceStorageUpdate{StorageIOPS: &iops, ResetStorageIOPS: true},
			wantErr: ".*cannot both set and reset storage_iops",
		},
		{
			name:    "set and reset throughput",
			update:  KeyspaceStorageUpdate{StorageThroughputMiBs: &throughput, ResetStorageThroughputMiBs: true},
			wantErr: ".*cannot both set and reset storage_throughput_mibs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			// Encode through the request, the way the client sends it.
			got, err := json.Marshal(&UpdateKeyspaceSettingsRequest{Storage: &tt.update})
			if tt.wantErr != "" {
				c.Assert(err, qt.ErrorMatches, tt.wantErr)
				return
			}

			c.Assert(err, qt.IsNil)
			c.Assert(string(got), qt.Equals, `{"storage":`+tt.want+`}`)
		})
	}
}
