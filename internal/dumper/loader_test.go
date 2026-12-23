package dumper

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/printer"
	"vitess.io/vitess/go/sqltypes"
)

func TestLoader(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	// fakedbs.
	{
		fakedbs.AddQueryPattern("create database if not exists `test.?`", &sqltypes.Result{})
		fakedbs.AddQuery("create table `t1-05-11` (`a` int(11) default null,`b` varchar(100) default null) engine=innodb", &sqltypes.Result{})
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("insert into .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("drop table .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("set foreign_key_checks=.*", &sqltypes.Result{})
	}

	cfg := &Config{
		Outdir:          c.TempDir(),
		User:            "mock",
		Password:        "mock",
		Threads:         16,
		Address:         address,
		IntervalMs:      500,
		OverwriteTables: true,
	}
	// Loader.
	loader, err := NewLoader(cfg)
	c.Assert(err, qt.IsNil)

	err = loader.Run(context.Background())
	c.Assert(err, qt.IsNil)
}

func TestRestoreTableSchema_WithComments(t *testing.T) {
	tests := []struct {
		name          string
		schemaContent string
		setupQueries  []string
		description   string
	}{
		{
			name: "schema with line comments at end",
			schemaContent: `CREATE TABLE example_table (
    id INT PRIMARY KEY
);
-- This is a comment
-- This is another comment`,
			setupQueries: []string{
				"CREATE TABLE example_table (\n    id INT PRIMARY KEY\n)",
			},
			description: "Should execute CREATE TABLE and skip trailing comments",
		},
		{
			name: "schema with ALTER TABLE after comments",
			schemaContent: `CREATE TABLE example_table (
    id INT PRIMARY KEY,
    name VARCHAR(100)
);
-- This is a comment
-- This is another comment
ALTER TABLE example_table
  ADD INDEX idx_name (name);`,
			setupQueries: []string{
				"CREATE TABLE example_table (\n    id INT PRIMARY KEY,\n    name VARCHAR(100)\n)",
			},
			description: "Should execute CREATE TABLE and ALTER TABLE, skipping comments in between",
		},
		{
			name: "schema with block comments",
			schemaContent: `/* This is a block comment */
CREATE TABLE example_table (
    id INT PRIMARY KEY
);`,
			setupQueries: []string{
				"CREATE TABLE example_table (\n    id INT PRIMARY KEY\n)",
			},
			description: "Should skip block comments and execute CREATE TABLE",
		},
		{
			name: "schema with interspersed comments",
			schemaContent: `CREATE TABLE example_table (
    id INT PRIMARY KEY
);
-- Comment between statements
ALTER TABLE example_table ADD COLUMN name VARCHAR(100);
-- Another comment
ALTER TABLE example_table ADD INDEX idx_id (id);`,
			setupQueries: []string{
				"CREATE TABLE example_table (\n    id INT PRIMARY KEY\n)",
			},
			description: "Should execute all SQL statements and skip all comment lines",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := qt.New(t)

			fakedbs := newMockMySQLHandler()
			address := startMockMySQLServer(t, fakedbs)

			// Set up mock expectations
			fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
			fakedbs.AddQueryPattern("set foreign_key_checks=.*", &sqltypes.Result{})
			fakedbs.AddQueryPattern("drop table .*", &sqltypes.Result{})
			fakedbs.AddQueryPattern("alter table .*", &sqltypes.Result{})

			// Add expected queries - if these aren't executed, the test will fail
			for _, query := range tt.setupQueries {
				fakedbs.AddQuery(query, &sqltypes.Result{})
			}

			// Create test schema file
			tempDir := c.TempDir()
			schemaFile := tempDir + "/testdb.test_table-schema.sql"
			err := os.WriteFile(schemaFile, []byte(tt.schemaContent), 0644)
			c.Assert(err, qt.IsNil)

			// Create loader
			cfg := &Config{
				Database:        "testdb",
				Outdir:          tempDir,
				User:            "mock",
				Password:        "mock",
				Threads:         1,
				Address:         address,
				IntervalMs:      500,
				OverwriteTables: true,
				ShowDetails:     false,
				Debug:           false,
			}
			loader, err := NewLoader(cfg)
			c.Assert(err, qt.IsNil)

			// Create connection pool
			pool, err := NewPool(loader.log, cfg.Threads, cfg.Address, cfg.User, cfg.Password, cfg.SessionVars, "")
			c.Assert(err, qt.IsNil)
			defer pool.Close()

			conn := pool.Get()
			defer pool.Put(conn)

			// Execute restoreTableSchema - should not return error if all expected queries are executed
			err = loader.restoreTableSchema(cfg.OverwriteTables, []string{schemaFile}, conn)
			c.Assert(err, qt.IsNil, qt.Commentf("%s: failed to restore table schema", tt.description))
		})
	}
}

func TestRestoreTableSchema_DropTableCalledOnce(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	// Set up mock expectations
	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("set foreign_key_checks=.*", &sqltypes.Result{})

	dropQuery := "DROP TABLE IF EXISTS `testdb`.`test_table`"
	fakedbs.AddQuery(dropQuery, &sqltypes.Result{})
	fakedbs.AddQuery("CREATE TABLE test_table (\n    id INT PRIMARY KEY\n)", &sqltypes.Result{})

	// Create test schema file with comments at the end (the original bug scenario)
	tempDir := c.TempDir()
	schemaFile := tempDir + "/testdb.test_table-schema.sql"
	schemaContent := `CREATE TABLE test_table (
    id INT PRIMARY KEY
);
-- This is a comment
-- This is another comment`
	err := os.WriteFile(schemaFile, []byte(schemaContent), 0644)
	c.Assert(err, qt.IsNil)

	// Create loader
	cfg := &Config{
		Database:        "testdb",
		Outdir:          tempDir,
		User:            "mock",
		Password:        "mock",
		Threads:         1,
		Address:         address,
		IntervalMs:      500,
		OverwriteTables: true,
		ShowDetails:     false,
		Debug:           false,
	}
	loader, err := NewLoader(cfg)
	c.Assert(err, qt.IsNil)

	// Create connection pool
	pool, err := NewPool(loader.log, cfg.Threads, cfg.Address, cfg.User, cfg.Password, cfg.SessionVars, "")
	c.Assert(err, qt.IsNil)
	defer pool.Close()

	conn := pool.Get()
	defer pool.Put(conn)

	err = loader.restoreTableSchema(cfg.OverwriteTables, []string{schemaFile}, conn)
	c.Assert(err, qt.IsNil)
	c.Assert(fakedbs.GetQueryCalledNum(dropQuery), qt.Equals, 1)
}

func TestRestoreTableSchema_EscapesGeneratedIdentifiers(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)
	fakedbs.AddQuery("USE `test``db`", &sqltypes.Result{})
	fakedbs.AddQuery("SET FOREIGN_KEY_CHECKS=0", &sqltypes.Result{})
	fakedbs.AddQuery("DROP TABLE IF EXISTS `test``db`.`customer_report``$probe`", &sqltypes.Result{})
	fakedbs.AddQuery("CREATE TABLE `customer_report``$probe` (\n    id INT PRIMARY KEY\n)", &sqltypes.Result{})

	tempDir := c.TempDir()
	schemaFile := tempDir + "/test`db.customer_report`$probe-schema.sql"
	schemaContent := "CREATE TABLE `customer_report``$probe` (\n    id INT PRIMARY KEY\n);"
	err := os.WriteFile(schemaFile, []byte(schemaContent), 0644)
	c.Assert(err, qt.IsNil)

	cfg := &Config{
		Database:        "test`db",
		Outdir:          tempDir,
		User:            "mock",
		Password:        "mock",
		Threads:         1,
		Address:         address,
		IntervalMs:      500,
		OverwriteTables: true,
	}
	loader, err := NewLoader(cfg)
	c.Assert(err, qt.IsNil)

	pool, err := NewPool(loader.log, cfg.Threads, cfg.Address, cfg.User, cfg.Password, cfg.SessionVars, "")
	c.Assert(err, qt.IsNil)
	defer pool.Close()

	conn := pool.Get()
	defer pool.Put(conn)

	err = loader.restoreTableSchema(cfg.OverwriteTables, []string{schemaFile}, conn)
	c.Assert(err, qt.IsNil)
}

func TestRestoreViews_EscapesGeneratedIdentifiers(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)
	fakedbs.AddQuery("USE `test``db`", &sqltypes.Result{})
	fakedbs.AddQuery("SET FOREIGN_KEY_CHECKS=0", &sqltypes.Result{})
	fakedbs.AddQuery("DROP VIEW IF EXISTS `test``db`.`report``view`", &sqltypes.Result{})
	fakedbs.AddQueryPattern("create view .*", &sqltypes.Result{})

	tempDir := c.TempDir()
	viewFile := tempDir + "/test`db.report`view-schema-view.sql"
	viewContent := "CREATE VIEW `report``view` AS SELECT 1;"
	err := os.WriteFile(viewFile, []byte(viewContent), 0644)
	c.Assert(err, qt.IsNil)

	cfg := &Config{
		Database:        "test`db",
		Outdir:          tempDir,
		User:            "mock",
		Password:        "mock",
		Threads:         1,
		Address:         address,
		IntervalMs:      500,
		OverwriteTables: true,
	}
	loader, err := NewLoader(cfg)
	c.Assert(err, qt.IsNil)

	pool, err := NewPool(loader.log, cfg.Threads, cfg.Address, cfg.User, cfg.Password, cfg.SessionVars, "")
	c.Assert(err, qt.IsNil)
	defer pool.Close()

	conn := pool.Get()
	defer pool.Put(conn)

	err = loader.restoreViews(cfg.OverwriteTables, []string{viewFile}, conn)
	c.Assert(err, qt.IsNil)
}

func TestRestoreTable_EscapesUseDatabase(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)
	fakedbs.AddQuery("USE `test``db`", &sqltypes.Result{})
	fakedbs.AddQuery("SET FOREIGN_KEY_CHECKS=0", &sqltypes.Result{})
	fakedbs.AddQuery("INSERT INTO `customer_report``$probe` VALUES (1)", &sqltypes.Result{})

	tempDir := c.TempDir()
	dataFile := tempDir + "/test`db.customer_report`$probe.00001.sql"
	dataContent := "INSERT INTO `customer_report``$probe` VALUES (1);"
	err := os.WriteFile(dataFile, []byte(dataContent), 0644)
	c.Assert(err, qt.IsNil)

	cfg := &Config{
		Database:     "test`db",
		Outdir:       tempDir,
		User:         "mock",
		Password:     "mock",
		Threads:      1,
		Address:      address,
		IntervalMs:   500,
		MaxQuerySize: 1024,
	}
	loader, err := NewLoader(cfg)
	c.Assert(err, qt.IsNil)

	pool, err := NewPool(loader.log, cfg.Threads, cfg.Address, cfg.User, cfg.Password, cfg.SessionVars, "")
	c.Assert(err, qt.IsNil)
	defer pool.Close()

	conn := pool.Get()
	defer pool.Put(conn)

	_, err = loader.restoreTable(context.Background(), dataFile, conn)
	c.Assert(err, qt.IsNil)
}

func TestLoader_StatementAfterLeadingComment(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)
	fakedbs.AddQueryPattern(".*", &sqltypes.Result{})

	dir := c.TempDir()
	files := map[string]string{
		"testdb.t-schema.sql":      "/* users */\nCREATE TABLE t (id int);\n",
		"testdb.u-schema.sql":      "/* accounts\n-- one row per user */\nCREATE TABLE u (id int);\n",
		"testdb.v-schema-view.sql": "/* view */\nCREATE VIEW v AS SELECT 1;\n",
		"testdb.t.00001.sql":       "/* first batch */\nINSERT INTO t VALUES (1);\nINSERT INTO t VALUES (2);\n",
		"testdb.t.00002.sql":       "/* nothing to run here */\n",
	}
	for name, content := range files {
		c.Assert(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644), qt.IsNil)
	}

	loader, err := NewLoader(&Config{
		Outdir:       dir,
		User:         "mock",
		Password:     "mock",
		Threads:      1,
		Address:      address,
		IntervalMs:   500,
		Printer:      printer.NewPrinter(new(printer.Format)),
		MaxQuerySize: 1 << 20,
	})
	c.Assert(err, qt.IsNil)
	c.Assert(loader.Run(context.Background()), qt.IsNil)

	for _, query := range []string{
		"CREATE TABLE t (id int)",
		"CREATE TABLE u (id int)",
		"/* view */\nCREATE VIEW v AS SELECT 1",
		"/* first batch */\nINSERT INTO t VALUES (1)",
		"\nINSERT INTO t VALUES (2)",
	} {
		c.Check(fakedbs.GetQueryCalledNum(query), qt.Equals, 1, qt.Commentf("query %q", query))
	}
	c.Check(fakedbs.GetQueryCalledNum("/* nothing to run here */"), qt.Equals, 0)
}
