package database

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/mock"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"

	qt "github.com/frankban/quicktest"
)

func TestDatabase_CreateCmd(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Replicas, qt.IsNil) // Should be nil when not set

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdWithWaitPrintsReadyDatabase(t *testing.T) {
	t.Parallel()
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"
	createdAt := time.Date(2026, 8, 11, 23, 21, 50, 0, time.UTC)
	readyAt := createdAt.Add(time.Minute)
	pending := &ps.Database{
		Name:      db,
		State:     ps.DatabasePending,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}
	ready := &ps.Database{
		Name:      db,
		State:     ps.DatabaseReady,
		CreatedAt: createdAt,
		UpdatedAt: readyAt,
	}

	svc := &mock.DatabaseService{
		CreateFn: func(_ context.Context, _ *ps.CreateDatabaseRequest) (*ps.Database, error) {
			return pending, nil
		},
		GetFn: func(_ context.Context, req *ps.GetDatabaseRequest) (*ps.Database, error) {
			c.Assert(req, qt.DeepEquals, &ps.GetDatabaseRequest{
				Organization: org,
				Database:     db,
			})
			return ready, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: org},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(_ context.Context, req *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{RemainingFreeDatabases: 1, Name: req.Organization}, nil
					},
				},
			}, nil
		},
	}
	debug := false
	ch.SetDebug(&debug)

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--wait"})
	c.Assert(cmd.Execute(), qt.IsNil)
	c.Assert(svc.GetFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, ready)
}

func TestDatabase_CreateCmdWithReplicasZero(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Replicas, qt.IsNotNil)   // Should be set when explicitly passed
			c.Assert(*req.Replicas, qt.Equals, 0) // Should be 0

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--replicas", "0"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdPostgres(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Kind, qt.Equals, ps.DatabaseEnginePostgres)

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--engine", "postgresql"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdWithReplicas(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Replicas, qt.IsNotNil)
			c.Assert(*req.Replicas, qt.Equals, 3)

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--replicas", "3"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdWithStorageMySQLError(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Fatal("CreateFn should not be called for MySQL with storage flags")
			return nil, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--min-storage", "10737418240"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNotNil)
	c.Assert(err, qt.ErrorMatches, ".*only supported for Postgres or Neki.*")
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestDatabase_CreateCmdWithStorage(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Kind, qt.Equals, ps.DatabaseEnginePostgres)
			c.Assert(req.Storage, qt.IsNotNil)
			c.Assert(req.Storage.MinimumStorageBytes, qt.IsNotNil)
			c.Assert(*req.Storage.MinimumStorageBytes, qt.Equals, int64(10737418240))
			c.Assert(req.Storage.MaximumStorageBytes, qt.IsNotNil)
			c.Assert(*req.Storage.MaximumStorageBytes, qt.Equals, int64(107374182400))

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--engine", "postgresql", "--min-storage", "10737418240", "--max-storage", "107374182400"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdPostgresWithMajorVersion(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Kind, qt.Equals, ps.DatabaseEnginePostgres)
			c.Assert(req.MajorVersion, qt.Equals, "17")
			c.Assert(req.MinorVersion, qt.Equals, "")

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--engine", "postgresql", "--major-version", "17"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdNekiWithVersion(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	org := "planetscale"
	db := "planetscale"

	res := &ps.Database{Name: "foo"}

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Organization, qt.Equals, org)
			c.Assert(req.Name, qt.Equals, db)
			c.Assert(req.Region, qt.Equals, "us-east")
			c.Assert(req.Kind, qt.Equals, ps.DatabaseEngineNeki)
			c.Assert(req.MajorVersion, qt.Equals, "19")
			c.Assert(req.MinorVersion, qt.Equals, "0")

			return res, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: org,
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
				Organizations: &mock.OrganizationsService{
					GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
						return &ps.Organization{
							RemainingFreeDatabases: 1,
							Name:                   request.Organization,
						}, nil
					},
				},
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{db, "--region", "us-east", "--engine", "neki", "--major-version", "19", "--minor-version", "0"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.JSONEquals, res)
}

func TestDatabase_CreateCmdRejectsUnsupportedMinorVersion(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing major", []string{"--engine", "neki"}, "--major-version is required with --minor-version"},
		{"PostgreSQL", []string{"--engine", "postgresql", "--major-version", "18"}, "--minor-version is only supported for Neki databases"},
		{"Vitess", []string{"--major-version", "18"}, "--minor-version is only supported for Neki databases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			cmd := CreateCmd(&cmdutil.Helper{Config: &config.Config{}})
			cmd.SetArgs(append([]string{"db", "--minor-version", "3"}, tt.args...))
			c.Assert(cmd.Execute(), qt.ErrorMatches, tt.want)
		})
	}
}

func TestDatabase_CreateCmdCloudflareBilling(t *testing.T) {
	tests := []struct {
		name  string
		value string
		stdin string
	}{
		{
			name:  "inline JSON",
			value: `{"account_id":"cf_account_123","timestamp":"1710000000","signature":"abc123sig"}`,
		},
		{
			name:  "JSON from stdin",
			value: "@-",
			stdin: `{"account_id":"cf_account_123","timestamp":"1710000000","signature":"abc123sig"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			var buf bytes.Buffer
			format := printer.JSON
			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&buf)

			const (
				org = "planetscale"
				db  = "planetscale"
			)
			res := &ps.Database{Name: "foo"}
			svc := &mock.DatabaseService{
				CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
					c.Assert(req.Organization, qt.Equals, org)
					c.Assert(req.Name, qt.Equals, db)
					c.Assert(req.CloudflareAccountID, qt.Equals, "cf_account_123")
					c.Assert(req.CloudflareTimestamp, qt.Equals, "1710000000")
					c.Assert(req.CloudflareSignature, qt.Equals, "abc123sig")
					return res, nil
				},
			}
			ch := &cmdutil.Helper{
				Printer: p,
				Config:  &config.Config{Organization: org},
				Client: func() (*ps.Client, error) {
					return &ps.Client{
						Databases: svc,
						Organizations: &mock.OrganizationsService{
							GetFn: func(ctx context.Context, request *ps.GetOrganizationRequest) (*ps.Organization, error) {
								return &ps.Organization{
									RemainingFreeDatabases: 1,
									Name:                   request.Organization,
								}, nil
							},
						},
					}, nil
				},
			}

			cmd := CreateCmd(ch)
			cmd.SetIn(strings.NewReader(tt.stdin))
			cmd.SetArgs([]string{db, "--region", "us-east", "--cloudflare-billing", tt.value})
			err := cmd.Execute()

			c.Assert(err, qt.IsNil)
			c.Assert(svc.CreateFnInvoked, qt.IsTrue)
			c.Assert(buf.String(), qt.JSONEquals, res)
		})
	}
}

func TestParseCloudflareBillingErrors(t *testing.T) {
	tests := []struct {
		name  string
		value string
		match string
	}{
		{
			name:  "invalid JSON",
			value: `{`,
			match: `parsing --cloudflare-billing JSON: unexpected EOF`,
		},
		{
			name:  "unknown field",
			value: `{"account_id":"account","timestamp":"123","signature":"sig","extra":"value"}`,
			match: `parsing --cloudflare-billing JSON: json: unknown field "extra"`,
		},
		{
			name:  "missing field",
			value: `{"account_id":"account","timestamp":"123"}`,
			match: `--cloudflare-billing requires non-empty "account_id", "timestamp", and "signature" fields`,
		},
		{
			name:  "multiple values",
			value: `{"account_id":"account","timestamp":"123","signature":"sig"} {}`,
			match: `parsing --cloudflare-billing JSON: multiple JSON values are not allowed`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			_, err := parseCloudflareBilling(tt.value, strings.NewReader(""))
			c.Assert(err, qt.ErrorMatches, tt.match)
		})
	}
}

func TestDatabase_CreateCmdCloudflareBillingInvalid(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Fatalf("Create should not be called with invalid Cloudflare billing JSON")
			return nil, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: "planetscale",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{
				Databases: svc,
			}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"planetscale", "--cloudflare-billing", `{"account_id":"cf_account_123"}`})
	err := cmd.Execute()

	c.Assert(err, qt.ErrorMatches, `.*--cloudflare-billing requires non-empty "account_id", "timestamp", and "signature" fields.*`)
	c.Assert(svc.CreateFnInvoked, qt.IsFalse)
}

func TestDatabase_CreateCmdCloudflareFlagHidden(t *testing.T) {
	c := qt.New(t)

	cmd := CreateCmd(&cmdutil.Helper{})
	flag := cmd.Flags().Lookup("cloudflare-billing")
	c.Assert(flag, qt.IsNotNil)
	c.Assert(flag.Hidden, qt.IsTrue)
	for _, removed := range []string{"cloudflare-account-id", "cloudflare-timestamp", "cloudflare-signature"} {
		c.Assert(cmd.Flags().Lookup(removed), qt.IsNil)
	}
}

const testEncryptionKeyID = "arn:aws:kms:us-east-1:123456789012:key/mrk-1234abcd12ab34cd56ef1234567890ab"

func TestDatabase_CreateCmdWithEncryptionKey(t *testing.T) {
	c := qt.New(t)

	var buf bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetResourceOutput(&buf)

	svc := &mock.DatabaseService{
		CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
			c.Assert(req.Kind, qt.Equals, ps.DatabaseEnginePostgres)
			c.Assert(req.EncryptionKeyID, qt.Equals, testEncryptionKeyID)

			return &ps.Database{Name: req.Name, Kind: req.Kind, EncryptionKeyID: req.EncryptionKeyID}, nil
		},
	}

	ch := &cmdutil.Helper{
		Printer: p,
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return &ps.Client{Databases: svc}, nil
		},
	}

	cmd := CreateCmd(ch)
	cmd.SetArgs([]string{"pg-db", "--region", "us-east", "--engine", "postgres", "--encryption-key-id", " " + testEncryptionKeyID + "\n"})
	err := cmd.Execute()

	c.Assert(err, qt.IsNil)
	c.Assert(svc.CreateFnInvoked, qt.IsTrue)
	c.Assert(buf.String(), qt.Contains, `"encryption_key_id": "`+testEncryptionKeyID+`"`)
	c.Assert(cmd.Flags().Lookup("encryption-key-id").Hidden, qt.IsTrue)
}

func TestDatabase_CreateCmdEncryptionKeyErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "mysql",
			args:    []string{"--encryption-key-id", testEncryptionKeyID},
			wantErr: ".*only supported for Postgres databases.*",
		},
		{
			name:    "neki",
			args:    []string{"--engine", "neki", "--encryption-key-id", testEncryptionKeyID},
			wantErr: ".*only supported for Postgres databases.*",
		},
		{
			name:    "empty",
			args:    []string{"--engine", "postgresql", "--encryption-key-id", ""},
			wantErr: ".*--encryption-key-id cannot be empty.*",
		},
		{
			name:    "whitespace",
			args:    []string{"--engine", "postgresql", "--encryption-key-id", "  "},
			wantErr: ".*--encryption-key-id cannot be empty.*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			format := printer.JSON
			p := printer.NewPrinter(&format)
			p.SetResourceOutput(&bytes.Buffer{})

			svc := &mock.DatabaseService{
				CreateFn: func(ctx context.Context, req *ps.CreateDatabaseRequest) (*ps.Database, error) {
					return &ps.Database{Name: req.Name}, nil
				},
			}

			ch := &cmdutil.Helper{
				Printer: p,
				Config:  &config.Config{Organization: "planetscale"},
				Client: func() (*ps.Client, error) {
					return &ps.Client{Databases: svc}, nil
				},
			}

			cmd := CreateCmd(ch)
			cmd.SetArgs(append([]string{"db", "--region", "us-east"}, tt.args...))
			err := cmd.Execute()

			c.Assert(err, qt.ErrorMatches, tt.wantErr)
			c.Assert(svc.CreateFnInvoked, qt.IsFalse)
		})
	}
}
