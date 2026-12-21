package size

import (
	"bytes"
	"context"
	"net/url"
	"testing"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	"github.com/planetscale/cli/internal/printer"
	"github.com/planetscale/cli/internal/testutil"

	qt "github.com/frankban/quicktest"
	ps "github.com/planetscale/cli/internal/planetscale"
)

func TestSizeCluster_ListCmd_DefaultShowsAll(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"

	mysqlSKUs := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39)},
	}
	postgresSKUs := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39)},
	}

	callCount := 0
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			c.Assert(req.Organization, qt.Equals, org)
			callCount++
			switch callCount {
			case 1:
				return mysqlSKUs, nil
			case 2:
				return postgresSKUs, nil
			default:
				return postgresSKUs, nil
			}
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: svc,
			}, nil
		},
	}

	cmd := ListCmd(ch)
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListClusterSKUsFnInvoked, qt.IsTrue)
	c.Assert(callCount, qt.Equals, 3) // MySQL, PostgreSQL, and Neki

	// Verify output contains clusters from both engines
	c.Assert(buf.String(), qt.Contains, "PS-10")
}

func TestSizeCluster_ListCmd_PostgreSQL(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"

	orig := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39), ReplicaRate: testutil.Pointer[int64](13)},
	}
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return orig, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: svc,
			}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--engine", "postgresql"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListClusterSKUsFnInvoked, qt.IsTrue)

	// PostgreSQL clusters use ClusterSKUSingleEngine type (no engine column, has configuration and replicas)
	// Each cluster shows twice: once as HA and once as single node
	res := []*ClusterSKUSingleEngine{
		{Configuration: "highly available", Replicas: "2", orig: orig[0], rate: orig[0].Rate},
		{Configuration: "single node", Replicas: "0", orig: orig[0], rate: orig[0].ReplicaRate},
	}

	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestSizeCluster_ListCmd_Neki(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"

	orig := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39), ReplicaRate: testutil.Pointer[int64](13)},
	}
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return orig, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: svc,
			}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--engine", "neki"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListClusterSKUsFnInvoked, qt.IsTrue)

	res := []*ClusterSKUSingleEngine{
		{Configuration: "highly available", Replicas: "2", orig: orig[0], rate: orig[0].Rate},
		{Configuration: "single node", Replicas: "0", orig: orig[0], rate: orig[0].ReplicaRate},
	}

	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestSizeCluster_ListCmd_MySQL(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"

	orig := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39)},
	}
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			c.Assert(req.Organization, qt.Equals, org)
			return orig, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Organizations: svc,
			}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--engine", "mysql"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.ListClusterSKUsFnInvoked, qt.IsTrue)

	// MySQL uses ClusterSKUSingleEngine type (no engine column, but has configuration and replicas)
	res := []*ClusterSKUSingleEngine{
		{Configuration: "highly available", Replicas: "2", orig: orig[0], rate: orig[0].Rate},
	}

	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestSizeCluster_ListCmd_External(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	orig := []*ps.ClusterSKU{
		{Name: "PS-10", Enabled: true, Rate: testutil.Pointer[int64](39)},
	}
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			c.Assert(req.Organization, qt.Equals, org)

			values := &ps.ListOptions{URLValues: &url.Values{}}
			for _, opt := range opts {
				c.Assert(opt(values), qt.IsNil)
			}
			c.Assert(values.URLValues.Get("external"), qt.Equals, "true")
			c.Assert(values.URLValues.Get("rates"), qt.Equals, "true")

			return orig, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Organizations: svc}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--external"})

	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.ListClusterSKUsFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, []*ClusterSKUSingleEngine{
		{Configuration: "external", Replicas: "1", orig: orig[0], rate: orig[0].Rate},
	})
}

func TestSizeCluster_ListCmd_ExternalNeki(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	orig := []*ps.ClusterSKU{
		{Name: "PS_20E_AWS_X86_NEKI", DisplayName: "PS-20", Enabled: true, Rate: testutil.Pointer[int64](59)},
	}
	svc := &mock.OrganizationsService{
		ListClusterSKUsFn: func(ctx context.Context, req *ps.ListOrganizationClusterSKUsRequest, opts ...ps.ListOption) ([]*ps.ClusterSKU, error) {
			values := &ps.ListOptions{URLValues: &url.Values{}}
			for _, opt := range opts {
				c.Assert(opt(values), qt.IsNil)
			}
			c.Assert(values.URLValues.Get("external"), qt.Equals, "true")
			c.Assert(values.URLValues.Get("engine"), qt.Equals, "neki")

			return orig, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Organizations: svc}, nil
		},
	}

	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--external", "--engine", "neki"})

	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(buf.String(), qt.JSONEquals, []*ClusterSKUSingleEngine{
		{Configuration: "external", Replicas: "1", orig: orig[0], rate: orig[0].Rate},
	})
}

func TestSizeCluster_ListCmd_ExternalRejectsOtherEngines(t *testing.T) {
	c := qt.New(t)
	ch := &cmdutil.Helper{
		Config: &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{}, nil
		},
	}
	cmd := ListCmd(ch)
	cmd.SetArgs([]string{"--external", "--engine", "postgresql"})

	c.Assert(cmd.Execute(), qt.ErrorMatches, "--external only supports the mysql and neki engines")
}

func TestShouldIncludeCluster(t *testing.T) {
	c := qt.New(t)

	tests := []struct {
		name      string
		sku       *ps.ClusterSKU
		onlyMetal bool
		want      bool
	}{
		{
			name:      "enabled cluster with rate is included",
			sku:       &ps.ClusterSKU{Enabled: true, Rate: testutil.Pointer[int64](100)},
			onlyMetal: false,
			want:      true,
		},
		{
			name:      "disabled cluster is excluded",
			sku:       &ps.ClusterSKU{Enabled: false, Rate: testutil.Pointer[int64](100)},
			onlyMetal: false,
			want:      false,
		},
		{
			name:      "cluster without rate is excluded",
			sku:       &ps.ClusterSKU{Enabled: true, Rate: nil},
			onlyMetal: false,
			want:      false,
		},
		{
			name:      "PS-DEV cluster is excluded",
			sku:       &ps.ClusterSKU{Enabled: true, Rate: testutil.Pointer[int64](100), DisplayName: "PS-DEV"},
			onlyMetal: false,
			want:      false,
		},
		{
			name:      "metal cluster included when onlyMetal is true",
			sku:       &ps.ClusterSKU{Enabled: true, Rate: testutil.Pointer[int64](100), Metal: true},
			onlyMetal: true,
			want:      true,
		},
		{
			name:      "non-metal cluster excluded when onlyMetal is true",
			sku:       &ps.ClusterSKU{Enabled: true, Rate: testutil.Pointer[int64](100), Metal: false},
			onlyMetal: true,
			want:      false,
		},
	}

	for _, tt := range tests {
		c.Run(tt.name, func(c *qt.C) {
			got := shouldIncludeCluster(tt.sku, tt.onlyMetal)
			c.Assert(got, qt.Equals, tt.want)
		})
	}
}

func TestParseDatabaseEngine(t *testing.T) {
	c := qt.New(t)

	tests := []struct {
		input       string
		wantEngine  ps.DatabaseEngine
		wantShowAll bool
		wantErr     bool
	}{
		{input: "", wantEngine: ps.DatabaseEngineMySQL, wantShowAll: true, wantErr: false},
		{input: "mysql", wantEngine: ps.DatabaseEngineMySQL, wantShowAll: false, wantErr: false},
		{input: "postgresql", wantEngine: ps.DatabaseEnginePostgres, wantShowAll: false, wantErr: false},
		{input: "postgres", wantEngine: ps.DatabaseEnginePostgres, wantShowAll: false, wantErr: false},
		{input: "neki", wantEngine: ps.DatabaseEngineNeki, wantShowAll: false, wantErr: false},
		{input: "invalid", wantEngine: ps.DatabaseEngineMySQL, wantShowAll: false, wantErr: true},
	}

	for _, tt := range tests {
		c.Run(tt.input, func(c *qt.C) {
			engine, showAll, err := parseDatabaseEngine(tt.input)
			if tt.wantErr {
				c.Assert(err, qt.IsNotNil)
			} else {
				c.Assert(err, qt.IsNil)
			}
			c.Assert(engine, qt.Equals, tt.wantEngine)
			c.Assert(showAll, qt.Equals, tt.wantShowAll)
		})
	}
}

func TestPostgresSingleNodeRateCalculation(t *testing.T) {
	c := qt.New(t)

	// Test that PostgreSQL single node rate uses replica_rate from the API
	tests := []struct {
		name         string
		rate         int64
		replicaRate  int64
		expectedRate string // Expected formatted rate string
	}{
		{name: "standard replica rate", rate: 300, replicaRate: 100, expectedRate: "$100"},
		{name: "different replica rate", rate: 100, replicaRate: 34, expectedRate: "$34"},
		{name: "rate of 39 with replica_rate of 13", rate: 39, replicaRate: 13, expectedRate: "$13"},
	}

	for _, tt := range tests {
		c.Run(tt.name, func(c *qt.C) {
			sku := &ps.ClusterSKU{
				Name:        "PS-10",
				Enabled:     true,
				Rate:        &tt.rate,
				ReplicaRate: &tt.replicaRate,
				Metal:       false, // Non-metal so single node is created
			}

			items := []clusterSKUWithEngine{
				{sku: sku, engine: ps.DatabaseEnginePostgres},
			}

			clusters := toClusterSKUs(items, false)

			// Should have 2 entries: HA and single node
			c.Assert(len(clusters), qt.Equals, 2)

			// First is HA with full rate and replicas=2
			c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
			c.Assert(clusters[0].Replicas, qt.Equals, "2")

			// Second is single node with replica_rate and replicas=0
			c.Assert(clusters[1].Configuration, qt.Equals, "single node")
			c.Assert(clusters[1].Replicas, qt.Equals, "0")
			c.Assert(clusters[1].Price, qt.Equals, tt.expectedRate)
		})
	}
}

func TestPostgresMetalOnlyShowsHA(t *testing.T) {
	c := qt.New(t)

	rate := int64(1000)
	sku := &ps.ClusterSKU{
		Name:    "PS-METAL",
		Enabled: true,
		Rate:    &rate,
		Metal:   true, // Metal cluster
	}

	items := []clusterSKUWithEngine{
		{sku: sku, engine: ps.DatabaseEnginePostgres},
	}

	clusters := toClusterSKUs(items, false)

	// Metal clusters only show as HA, no single node option
	c.Assert(len(clusters), qt.Equals, 1)
	c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
	c.Assert(clusters[0].Replicas, qt.Equals, "2")
}

func TestToClusterSKUsSingleEngine_Postgres(t *testing.T) {
	c := qt.New(t)

	rate := int64(39)
	replicaRate := int64(13)
	sku := &ps.ClusterSKU{
		Name:        "PS-10",
		Enabled:     true,
		Rate:        &rate,
		ReplicaRate: &replicaRate,
		Metal:       false,
	}

	items := []clusterSKUWithEngine{
		{sku: sku, engine: ps.DatabaseEnginePostgres},
	}

	clusters := toClusterSKUsSingleEngine(items, false)

	// Should have 2 entries: HA and single node
	c.Assert(len(clusters), qt.Equals, 2)

	// First is HA with replicas=2
	c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
	c.Assert(clusters[0].Replicas, qt.Equals, "2")
	c.Assert(clusters[0].Price, qt.Equals, "$39")

	// Second is single node with replicas=0, using replica_rate
	c.Assert(clusters[1].Configuration, qt.Equals, "single node")
	c.Assert(clusters[1].Replicas, qt.Equals, "0")
	c.Assert(clusters[1].Price, qt.Equals, "$13")
}

func TestToClusterSKUsSingleEngine_MySQL(t *testing.T) {
	c := qt.New(t)

	rate := int64(39)
	sku := &ps.ClusterSKU{
		Name:    "PS-10",
		Enabled: true,
		Rate:    &rate,
	}

	items := []clusterSKUWithEngine{
		{sku: sku, engine: ps.DatabaseEngineMySQL},
	}

	clusters := toClusterSKUsSingleEngine(items, false)

	// MySQL should have 1 entry: always highly available with 2 replicas
	c.Assert(len(clusters), qt.Equals, 1)
	c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
	c.Assert(clusters[0].Replicas, qt.Equals, "2")
	c.Assert(clusters[0].Price, qt.Equals, "$39")
}

func TestToClusterSKUsSingleEngine_PostgresMetalOnlyShowsHA(t *testing.T) {
	c := qt.New(t)

	rate := int64(1000)
	sku := &ps.ClusterSKU{
		Name:    "PS-METAL",
		Enabled: true,
		Rate:    &rate,
		Metal:   true, // Metal cluster
	}

	items := []clusterSKUWithEngine{
		{sku: sku, engine: ps.DatabaseEnginePostgres},
	}

	clusters := toClusterSKUsSingleEngine(items, false)

	// Metal clusters only show as HA, no single node option
	c.Assert(len(clusters), qt.Equals, 1)
	c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
	c.Assert(clusters[0].Replicas, qt.Equals, "2")
}

func TestFormatClusterFields(t *testing.T) {
	c := qt.New(t)

	storage := int64(100 * 1024 * 1024 * 1024) // 100 GB in bytes
	rate := int64(50)
	sku := &ps.ClusterSKU{
		Name:    "PS-10",
		CPU:     "2",
		Memory:  8 * 1024 * 1024 * 1024, // 8 GB in bytes
		Storage: &storage,
		Rate:    &rate,
	}

	name, cpu, memory, storageStr, price := formatClusterFields(sku, nil)

	c.Assert(name, qt.Equals, "PS-10")
	c.Assert(cpu, qt.Equals, "2 vCPUs")
	c.Assert(memory, qt.Equals, "8 GB")
	c.Assert(storageStr, qt.Equals, "100 GB")
	c.Assert(price, qt.Equals, "$50")

	// Test with rate override
	overrideRate := int64(25)
	_, _, _, _, priceOverride := formatClusterFields(sku, &overrideRate)

	c.Assert(priceOverride, qt.Equals, "$25")
}

func TestMySQLClustersHaveCorrectReplicas(t *testing.T) {
	c := qt.New(t)

	rate := int64(100)
	sku := &ps.ClusterSKU{
		Name:    "PS-10",
		Enabled: true,
		Rate:    &rate,
	}

	items := []clusterSKUWithEngine{
		{sku: sku, engine: ps.DatabaseEngineMySQL},
	}

	// Test with full format (all engines view)
	clusters := toClusterSKUs(items, false)
	c.Assert(len(clusters), qt.Equals, 1)
	c.Assert(clusters[0].Configuration, qt.Equals, "highly available")
	c.Assert(clusters[0].Replicas, qt.Equals, "2")
	c.Assert(clusters[0].Engine, qt.Equals, "mysql")

	// Test with single engine format
	clustersSingle := toClusterSKUsSingleEngine(items, false)
	c.Assert(len(clustersSingle), qt.Equals, 1)
	c.Assert(clustersSingle[0].Configuration, qt.Equals, "highly available")
	c.Assert(clustersSingle[0].Replicas, qt.Equals, "2")
}
