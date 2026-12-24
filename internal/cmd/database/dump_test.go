package database

import (
	"errors"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func TestParseColumnIncludes(t *testing.T) {
	c := qt.New(t)

	tests := []struct {
		name        string
		columns     []string
		want        map[string]map[string]bool
		wantErr     bool
		errContains string
	}{
		{
			name:    "single table single column",
			columns: []string{"users:id"},
			want: map[string]map[string]bool{
				"users": {"id": true},
			},
		},
		{
			name:    "single table multiple columns",
			columns: []string{"users:id,name,email"},
			want: map[string]map[string]bool{
				"users": {"id": true, "name": true, "email": true},
			},
		},
		{
			name:    "multiple tables",
			columns: []string{"users:id,name", "orders:id,total"},
			want: map[string]map[string]bool{
				"users":  {"id": true, "name": true},
				"orders": {"id": true, "total": true},
			},
		},
		{
			name:    "columns with whitespace",
			columns: []string{"users: id , name , email "},
			want: map[string]map[string]bool{
				"users": {"id": true, "name": true, "email": true},
			},
		},
		{
			name:    "same table specified multiple times merges columns",
			columns: []string{"users:id", "users:name,email"},
			want: map[string]map[string]bool{
				"users": {"id": true, "name": true, "email": true},
			},
		},
		{
			name:    "empty input",
			columns: []string{},
			want:    map[string]map[string]bool{},
		},
		{
			name:        "missing colon",
			columns:     []string{"users-id,name"},
			wantErr:     true,
			errContains: "expected 'table:col1,col2' format",
		},
		{
			name:        "empty table name",
			columns:     []string{":id,name"},
			wantErr:     true,
			errContains: "table name cannot be empty",
		},
		{
			name:        "empty column list",
			columns:     []string{"users:"},
			wantErr:     true,
			errContains: "at least one column must be specified",
		},
		{
			name:        "only whitespace columns",
			columns:     []string{"users: , , "},
			wantErr:     true,
			errContains: "at least one column must be specified",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseColumnIncludes(tt.columns)

			if tt.wantErr {
				c.Assert(err, qt.IsNotNil)
				if tt.errContains != "" {
					c.Assert(err.Error(), qt.Contains, tt.errContains)
				}
				return
			}

			c.Assert(err, qt.IsNil)
			c.Assert(got, qt.DeepEquals, tt.want)
		})
	}
}

func TestDump_ReadOnlyRegionFlagConflicts(t *testing.T) {
	c := qt.New(t)

	format := printer.Human
	p := printer.NewPrinter(&format)
	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			Organization: "planetscale",
		},
		Client: func() (*ps.Client, error) {
			return &ps.Client{}, nil
		},
	}

	cmd := DumpCmd(ch)
	cmd.SetArgs([]string{"db", "main", "--read-only-region", "eu-west", "--rdonly"})
	err := cmd.Execute()
	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "cannot be combined")

	cmd = DumpCmd(ch)
	cmd.SetArgs([]string{"db", "main", "--read-only-region", "eu-west", "--replica"})
	err = cmd.Execute()
	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "cannot be combined")
}

func TestShardUseCommand(t *testing.T) {
	c := qt.New(t)

	c.Assert(shardUseCommand("commerce", "-80", false, false), qt.Equals, "USE `commerce/-80`;")
	c.Assert(shardUseCommand("commerce", "-80", true, false), qt.Equals, "USE `commerce/-80@replica`;")
	c.Assert(shardUseCommand("commerce", "-80", false, true), qt.Equals, "USE `commerce/-80@rdonly`;")
	c.Assert(shardUseCommand("key`space", "sh`ard", false, false), qt.Equals, "USE `key``space/sh``ard`;")
}

func TestParseWheres(t *testing.T) {
	c := qt.New(t)

	got, err := parseWheres("users,orders", `id IN (1,2,3),state = 'a,b' AND note <> 'it\'s, (done'`)
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.DeepEquals, map[string]string{
		"users":  "id IN (1,2,3)",
		"orders": `state = 'a,b' AND note <> 'it\'s, (done'`,
	})

	got, err = parseWheres("users,orders", "COALESCE(a, 0) > 1")
	c.Assert(err, qt.IsNil)
	c.Assert(got, qt.DeepEquals, map[string]string{"users": "COALESCE(a, 0) > 1"})
}

func TestDump_MoreWheresThanTables(t *testing.T) {
	c := qt.New(t)

	format := printer.Human
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
		Config:  &config.Config{Organization: "planetscale"},
		Client: func() (*ps.Client, error) {
			return nil, errors.New("no client")
		},
	}

	cmd := DumpCmd(ch)
	cmd.SetArgs([]string{"db", "main", "--tables", "users", "--wheres", "id > 1,id < 9"})
	err := cmd.Execute()
	c.Assert(err, qt.ErrorMatches, "invalid --wheres: got 2 WHERE clauses for 1 tables")
}
