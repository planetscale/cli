package planetscale

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	qt "github.com/frankban/quicktest"
)

func TestJoinPath(t *testing.T) {
	c := qt.New(t)
	c.Assert(joinPath("v1/organizations", "acme", "databases"), qt.Equals, "v1/organizations/acme/databases")
	c.Assert(joinPath("v1/organizations", "", "databases"), qt.Equals, "v1/organizations/databases")
	c.Assert(joinPath("v1/organizations", ".."), qt.Equals, "v1/organizations/..")
}

func TestValidatePath(t *testing.T) {
	c := qt.New(t)
	for _, p := range []string{
		"v1/organizations/acme",
		"v1/organizations/acme/databases?page=1",
		"v1/organizations/acme/branches/main.v2",
		"v1/organizations/acme/branches/...",
	} {
		c.Assert(validatePath(p), qt.IsNil, qt.Commentf("path %q", p))
	}
	for _, p := range []string{
		"v1/organizations/acme/..",
		"v1/organizations/acme/./databases",
		"v1/organizations/acme/x/../..",
		"v1/organizations/acme/..?page=1",
	} {
		c.Assert(validatePath(p), qt.ErrorMatches, `invalid API path .* is not allowed as a path segment`, qt.Commentf("path %q", p))
	}
}

func TestDotSegmentsDoNotRetargetRequests(t *testing.T) {
	c := qt.New(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	defer ts.Close()

	client, err := NewClient(WithBaseURL(ts.URL))
	c.Assert(err, qt.IsNil)

	for _, id := range []string{"..", ".", "x/../.."} {
		err := client.NekiExternalShards.Delete(context.Background(), &DeleteNekiExternalShardRequest{
			Organization:  "acme",
			Database:      "app",
			Branch:        "main",
			ExternalShard: id,
		})
		c.Assert(err, qt.ErrorMatches, `.*is not allowed as a path segment`, qt.Commentf("id %q", id))

		err = client.NekiShards.Delete(context.Background(), &DeleteNekiShardRequest{
			Organization: "acme",
			Database:     "app",
			Branch:       "main",
			Shard:        id,
		})
		c.Assert(err, qt.ErrorMatches, `.*is not allowed as a path segment`, qt.Commentf("id %q", id))
	}
}
