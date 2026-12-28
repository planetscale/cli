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
	tests := []struct {
		name   string
		wheres string
		want   map[string]string
		err    string
	}{
		{
			name:   "commas in parentheses and quotes",
			wheres: `id IN (1,2,3),state = 'a,b' AND note <> 'it\'s, (done'`,
			want: map[string]string{
				"users":  "id IN (1,2,3)",
				"orders": `state = 'a,b' AND note <> 'it\'s, (done'`,
			},
		},
		{
			name:   "fewer clauses than tables",
			wheres: "COALESCE(a, 0) > 1",
			want:   map[string]string{"users": "COALESCE(a, 0) > 1"},
		},
		{
			name:   "nested parentheses",
			wheres: "(a IN (1,2) OR b IN (3,4)),c = 5",
			want:   map[string]string{"users": "(a IN (1,2) OR b IN (3,4))", "orders": "c = 5"},
		},
		{
			name:   "doubled quotes",
			wheres: `a = 'it''s, )' AND b = "x"",y",c = 5`,
			want:   map[string]string{"users": `a = 'it''s, )' AND b = "x"",y"`, "orders": "c = 5"},
		},
		{
			name:   "escaped backslash before closing quote",
			wheres: `path = 'C:\\',c = 5`,
			want:   map[string]string{"users": `path = 'C:\\'`, "orders": "c = 5"},
		},
		{
			name:   "backslash is literal in backticks",
			wheres: "`a,\\` = 1,c = 5",
			want:   map[string]string{"users": "`a,\\` = 1", "orders": "c = 5"},
		},
		{
			name:   "block comment with quotes, parens, and comma",
			wheres: "/* don't (split, here */ a = 1,b = 2",
			want:   map[string]string{"users": "/* don't (split, here */ a = 1", "orders": "b = 2"},
		},
		{
			name:   "double-dash line comment",
			wheres: "a = 1 -- don't (split, here\n,b = 2 --\ttrailing '(\n",
			want:   map[string]string{"users": "a = 1 -- don't (split, here\n", "orders": "b = 2 --\ttrailing '(\n"},
		},
		{
			name:   "double-dash at EOF and newline",
			wheres: "a = 1 --\n,b = 2 --",
			want:   map[string]string{"users": "a = 1 --\n", "orders": "b = 2 --"},
		},
		{
			name:   "double-dash without whitespace is not a comment",
			wheres: "a--b = 1,c = 2",
			want:   map[string]string{"users": "a--b = 1", "orders": "c = 2"},
		},
		{
			name:   "hash line comment",
			wheres: "a = 1 # don't (split, here\n,b = 2 # trailing ')",
			want:   map[string]string{"users": "a = 1 # don't (split, here\n", "orders": "b = 2 # trailing ')"},
		},
		{
			name:   "optimizer hint is opaque",
			wheres: "/*+ don't (split, here */ a = 1,b = 2",
			want:   map[string]string{"users": "/*+ don't (split, here */ a = 1", "orders": "b = 2"},
		},
		{
			name:   "executable comment with parens, quotes, and commas",
			wheres: "a = 1 /*! AND b IN (1,2) AND c = 'x,(' */,d = 3",
			want:   map[string]string{"users": "a = 1 /*! AND b IN (1,2) AND c = 'x,(' */", "orders": "d = 3"},
		},
		{
			name:   "comment terminator quoted in versioned executable comment",
			wheres: "a = 1 /*!50000 AND b = '*/,(' */,c = 3",
			want:   map[string]string{"users": "a = 1 /*!50000 AND b = '*/,(' */", "orders": "c = 3"},
		},
		{
			name:   "parenthesis opened in executable comment and closed after it",
			wheres: "a = 1 /*!50000 AND b IN (1 */,2),c = 3",
			want:   map[string]string{"users": "a = 1 /*!50000 AND b IN (1 */,2)", "orders": "c = 3"},
		},
		{
			name:   "top-level comma in executable comment does not split",
			wheres: "a = 1 /*!99999 , x */,b = 2",
			want:   map[string]string{"users": "a = 1 /*!99999 , x */", "orders": "b = 2"},
		},
		{
			name:   "block comment nested in executable comment",
			wheres: "a = 1 /*! /* don't ( */ AND b IN (1,2) */,c = 3",
			want:   map[string]string{"users": "a = 1 /*! /* don't ( */ AND b IN (1,2) */", "orders": "c = 3"},
		},
		{
			name:   "comment terminator outside a comment",
			wheres: "a */ 1,b = 2",
			want:   map[string]string{"users": "a */ 1", "orders": "b = 2"},
		},
		{name: "quote left open across executable comment end", wheres: "a = 1 /*! AND b = 'x */,c = 3", err: "unclosed ' quote"},
		{name: "extra parenthesis in executable comment", wheres: "a = 1 /*! ) */,b = 2", err: "unexpected closing parenthesis at position 11"},
		{name: "unclosed parenthesis in executable comment", wheres: "a = 1 /*! AND (b = 2 */,c = 3", err: "unclosed parenthesis"},
		{name: "unclosed executable comment", wheres: "a = 1 /*!50000 AND b = 2,c = 3", err: "unclosed executable comment"},
		{name: "line comment hides executable comment end", wheres: "a = 1 /*! -- x */,b = 2", err: "unclosed executable comment"},
		{name: "unclosed block comment", wheres: "/* unclosed,b = 2", err: "unclosed block comment"},
		{name: "extra closing parenthesis", wheres: "a = 1),b = 2", err: "unexpected closing parenthesis at position 6"},
		{name: "unclosed parenthesis", wheres: "id IN (1,2,b = 2", err: "unclosed parenthesis"},
		{name: "unclosed quote", wheres: "a = 'x,b = 2", err: "unclosed ' quote"},
		{name: "trailing backslash in quote", wheres: `a = 'x\`, err: "unclosed ' quote"},
		{name: "empty clause", wheres: " ,b = 2", err: "WHERE clause 1 is empty"},
		{name: "trailing comma", wheres: "a = 1,", err: "WHERE clause 2 is empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)
			got, err := parseWheres("users,orders", tt.wheres)
			if tt.err != "" {
				c.Assert(err, qt.ErrorMatches, tt.err)
				return
			}
			c.Assert(err, qt.IsNil)
			c.Assert(got, qt.DeepEquals, tt.want)
		})
	}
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
