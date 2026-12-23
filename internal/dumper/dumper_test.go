package dumper

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vitess.io/vitess/go/sqltypes"
	querypb "vitess.io/vitess/go/vt/proto/query"

	qt "github.com/frankban/quicktest"
)

func testRow(name, extra string) []sqltypes.Value {
	return []sqltypes.Value{
		sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte(name)),
		sqltypes.MakeTrusted(querypb.Type_BLOB, []byte("varchar(255)")),
		sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("YES")),
		sqltypes.MakeTrusted(querypb.Type_BINARY, []byte("")),
		sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, []byte("NULL")),
		sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte(extra)),
	}
}

func TestDumper(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult.Rows = append(selectResult.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", ""),
			testRow("not_deleted", "virtual generated"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test`\\..* .*", selectResult)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		Database:      "test",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat, err := os.ReadFile(cfg.Outdir + "/test.t1-05-11.00001.sql")
	c.Assert(err, qt.IsNil)

	want := strings.Contains(string(dat), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want, qt.IsTrue)
}

func TestDumperGeneratedFields(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult.Rows = append(selectResult.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", "VIRTUAL GENERATED"),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", "DEFAULT_GENERATED"),
			testRow("not_deleted", "STORED GENERATED"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test`\\..* .*", selectResult)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		Database:      "test",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat, err := os.ReadFile(cfg.Outdir + "/test.t1-05-11.00001.sql")
	c.Assert(err, qt.IsNil)

	insStmt := "INSERT INTO `t1-05-11`(`id`,`namei1`,`null`,`decimal`,`datetime`) VALUES"
	c.Assert(string(dat), qt.Contains, insStmt)
}

func TestDumperAll(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult1 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult1.Rows = append(selectResult1.Rows, row)
	}

	selectResult2 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1337")),
		}
		selectResult2.Rows = append(selectResult2.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Databases_in_database",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test2")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", ""),
			testRow("not_deleted", "virtual generated"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test2' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test1`\\..* .*", selectResult1)
		fakedbs.AddQueryPattern("select .* from `test2`\\..* .*", selectResult2)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat_test1, err_test1 := os.ReadFile(cfg.Outdir + "/test1.t1-05-11.00001.sql")
	c.Assert(err_test1, qt.IsNil)

	want_test1 := strings.Contains(string(dat_test1), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want_test1, qt.IsTrue)

	dat_test2, err_test2 := os.ReadFile(cfg.Outdir + "/test2.t1-05-11.00001.sql")
	c.Assert(err_test2, qt.IsNil)

	want_test2 := strings.Contains(string(dat_test2), `(1337)`)
	c.Assert(want_test2, qt.IsTrue)
}

func TestDumperMultiple(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult1 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult1.Rows = append(selectResult1.Rows, row)
	}

	selectResult2 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1337")),
		}
		selectResult2.Rows = append(selectResult2.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Databases_in_database",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test2")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", ""),
			testRow("not_deleted", "virtual generated"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test2' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test1`\\..* .*", selectResult1)
		fakedbs.AddQueryPattern("select .* from `test2`\\..* .*", selectResult2)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		Database:      "test1,test2",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat_test1, err_test1 := os.ReadFile(cfg.Outdir + "/test1.t1-05-11.00001.sql")
	c.Assert(err_test1, qt.IsNil)

	want_test1 := strings.Contains(string(dat_test1), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want_test1, qt.IsTrue)

	dat_test2, err_test2 := os.ReadFile(cfg.Outdir + "/test2.t1-05-11.00001.sql")
	c.Assert(err_test2, qt.IsNil)

	want_test2 := strings.Contains(string(dat_test2), `(1337)`)
	c.Assert(want_test2, qt.IsTrue)
}

func TestDumperSimpleRegexp(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult1 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult1.Rows = append(selectResult1.Rows, row)
	}

	selectResult2 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1337")),
		}
		selectResult2.Rows = append(selectResult2.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Databases_in_database",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test2")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test3")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test4")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test5")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", ""),
			testRow("not_deleted", "virtual generated"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test2' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test1`\\..* .*", selectResult1)
		fakedbs.AddQueryPattern("select .* from `test2`\\..* .*", selectResult2)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		DatabaseRegexp: "(test1|test2)",
		Outdir:         c.TempDir(),
		User:           "mock",
		Password:       "mock",
		Address:        address,
		ChunksizeInMB:  1,
		Threads:        16,
		StmtSize:       10000,
		IntervalMs:     500,
		SessionVars:    []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat_test1, err_test1 := os.ReadFile(cfg.Outdir + "/test1.t1-05-11.00001.sql")
	c.Assert(err_test1, qt.IsNil)

	want_test1 := strings.Contains(string(dat_test1), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want_test1, qt.IsTrue)

	dat_test2, err_test2 := os.ReadFile(cfg.Outdir + "/test2.t1-05-11.00001.sql")
	c.Assert(err_test2, qt.IsNil)

	want_test2 := strings.Contains(string(dat_test2), `(1337)`)
	c.Assert(want_test2, qt.IsTrue)
}

func TestDumperComplexRegexp(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult1 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult1.Rows = append(selectResult1.Rows, row)
	}

	selectResult2 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1337")),
		}
		selectResult2.Rows = append(selectResult2.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Databases_in_database",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test2")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("foo1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("bar2")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test5")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("namei1", ""),
			testRow("null", ""),
			testRow("decimal", ""),
			testRow("datetime", ""),
			testRow("not_deleted", "virtual generated"),
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test2' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test1`\\..* .*", selectResult1)
		fakedbs.AddQueryPattern("select .* from `test2`\\..* .*", selectResult2)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		DatabaseRegexp: "^[ets]+?[0-2]$",
		Outdir:         c.TempDir(),
		User:           "mock",
		Password:       "mock",
		Address:        address,
		ChunksizeInMB:  1,
		Threads:        16,
		StmtSize:       10000,
		IntervalMs:     500,
		SessionVars:    []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat_test1, err_test1 := os.ReadFile(cfg.Outdir + "/test1.t1-05-11.00001.sql")
	c.Assert(err_test1, qt.IsNil)

	want_test1 := strings.Contains(string(dat_test1), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want_test1, qt.IsTrue)

	dat_test2, err_test2 := os.ReadFile(cfg.Outdir + "/test2.t1-05-11.00001.sql")
	c.Assert(err_test2, qt.IsNil)

	want_test2 := strings.Contains(string(dat_test2), `(1337)`)
	c.Assert(want_test2, qt.IsTrue)
}

func TestDumperInvertMatch(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult1 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
			{
				Name: "name",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "namei1",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "null",
				Type: querypb.Type_NULL_TYPE,
			},
			{
				Name: "decimal",
				Type: querypb.Type_DECIMAL,
			},
			{
				Name: "datetime",
				Type: querypb.Type_DATETIME,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("11")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("11\"xx\"")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
			sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, nil),
			sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("210.01")),
			sqltypes.NULL,
		}
		selectResult1.Rows = append(selectResult1.Rows, row)
	}

	selectResult2 := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "id",
				Type: querypb.Type_INT32,
			},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 201710; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1337")),
		}
		selectResult2.Rows = append(selectResult2.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Table",
				Type: querypb.Type_VARCHAR,
			},
			{
				Name: "Create Table",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1-05-11` (`a` int(11) DEFAULT NULL,`b` varchar(100) DEFAULT NULL) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Tables_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1-05-11")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t2-05-11")),
			},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Views_in_test",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v1-2024-10-25")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("v2-2024-10-25")),
			},
		},
	}

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{
				Name: "Databases_in_database",
				Type: querypb.Type_VARCHAR,
			},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test2")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("mysql")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("sys")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("information_schema")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("performance_schema")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("not_deleted")),
				sqltypes.MakeTrusted(querypb.Type_BLOB, []byte("int")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("YES")),
				sqltypes.MakeTrusted(querypb.Type_BINARY, []byte("")),
				sqltypes.MakeTrusted(querypb.Type_NULL_TYPE, []byte("NULL")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("VIRTUAL GENERATED")),
			},
		},
	}

	// fakedbs.
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test2' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("select .* from `test1`\\..* .*", selectResult1)
		fakedbs.AddQueryPattern("select .* from `test2`\\..* .*", selectResult2)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		DatabaseRegexp:       "^(mysql|sys|information_schema|performance_schema)$",
		DatabaseInvertRegexp: true,
		Outdir:               c.TempDir(),
		User:                 "mock",
		Password:             "mock",
		Address:              address,
		ChunksizeInMB:        1,
		Threads:              16,
		StmtSize:             10000,
		IntervalMs:           500,
		SessionVars:          []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat_test1, err_test1 := os.ReadFile(cfg.Outdir + "/test1.t1-05-11.00001.sql")
	c.Assert(err_test1, qt.IsNil)

	want_test1 := strings.Contains(string(dat_test1), `(11,"11\"xx\"","",NULL,210.01,NULL)`)
	c.Assert(want_test1, qt.IsTrue)

	dat_test2, err_test2 := os.ReadFile(cfg.Outdir + "/test2.t1-05-11.00001.sql")
	c.Assert(err_test2, qt.IsNil)

	want_test2 := strings.Contains(string(dat_test2), `(1337)`)
	c.Assert(want_test2, qt.IsTrue)
}

// TestDumperKeepsRowsAtChunkBoundary checks that rows that are not yet part
// of an INSERT statement when a chunk file is flushed are still written, even
// when the table ends right after that flush.
func TestDumperKeepsRowsAtChunkBoundary(t *testing.T) {
	c := qt.New(t)

	log := xlog.NewStdLog(xlog.Level(xlog.INFO))
	fakedbs := driver.NewTestHandler(log)
	server, err := driver.MockMysqlServer(log, fakedbs)
	c.Assert(err, qt.IsNil)
	c.Cleanup(func() { server.Close() })

	payload := strings.Repeat("x", 1000)
	rowLen := len(`(1,"` + payload + `")`)
	stmtSize := 10 * rowLen
	// The last row is the first one to reach the 1 MiB chunk size, and it
	// does not complete an INSERT statement.
	numRows := (1024*1024 + rowLen - 1) / rowLen
	c.Assert(numRows%10, qt.Not(qt.Equals), 0)

	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "id", Type: querypb.Type_INT32},
			{Name: "name", Type: querypb.Type_VARCHAR},
		},
	}
	for i := 0; i < numRows; i++ {
		selectResult.Rows = append(selectResult.Rows, []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte(payload)),
		})
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `t1` (`id` int, `name` text) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "Tables_in_test", Type: querypb.Type_VARCHAR}},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1"))},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
		},
	}

	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show create table .*", schemaResult)
	fakedbs.AddQueryPattern("show tables from .*", tablesResult)
	fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
	fakedbs.AddQueryPattern("select .* from `test`\\..* .*", selectResult)
	fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})

	cfg := &Config{
		Database:      "test",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       server.Addr(),
		ChunksizeInMB: 1,
		Threads:       1,
		StmtSize:      stmtSize,
		IntervalMs:    500,
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)
	c.Assert(d.Run(context.Background()), qt.IsNil)

	files, err := filepath.Glob(filepath.Join(cfg.Outdir, "test.t1.*.sql"))
	c.Assert(err, qt.IsNil)

	dumpedRows := 0
	for _, file := range files {
		dat, err := os.ReadFile(file)
		c.Assert(err, qt.IsNil)
		dumpedRows += strings.Count(string(dat), `(1,"`+payload+`")`)
	}
	c.Assert(dumpedRows, qt.Equals, numRows)
}

func TestWriteFile(t *testing.T) {
	c := qt.New(t)

	file := "/tmp/xx.txt"
	defer os.Remove(file)

	{
		err := writeFile(file, "fake")
		c.Assert(err, qt.IsNil)
	}

	{
		err := writeFile("/xxu01/xx.txt", "fake")
		c.Assert(err, qt.Not(qt.IsNil))
	}
}

func TestDumperSchemaOnly(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	databasesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Database", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test1"))},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Tables_in_test1", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1"))},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{},
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `t1` (\n  `id` int(11) DEFAULT NULL\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4")),
			},
		},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
		},
	}

	// fakedbs setup
	{
		fakedbs.AddQueryPattern("show databases", databasesResult)
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test1' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
		// Note: No SELECT queries for data since we're in schema-only mode
	}

	cfg := &Config{
		Database:      "test1",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON', @@xx=1"},
		SchemaOnly:    true, // Enable schema-only mode
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	// Verify schema file exists
	schemaFile := cfg.Outdir + "/test1.t1-schema.sql"
	schemaData, err := os.ReadFile(schemaFile)
	c.Assert(err, qt.IsNil)
	c.Assert(strings.Contains(string(schemaData), "CREATE TABLE"), qt.IsTrue)

	// Verify no data files exist (since schema-only mode)
	dataFiles := []string{
		cfg.Outdir + "/test1.t1.00001.sql",
		cfg.Outdir + "/test1.t1.00002.sql",
	}
	for _, file := range dataFiles {
		_, err := os.ReadFile(file)
		c.Assert(os.IsNotExist(err), qt.IsTrue, qt.Commentf("Data file should not exist in schema-only mode: %s", file))
	}

	// Verify metadata file exists
	metadataFile := cfg.Outdir + "/metadata"
	_, err = os.ReadFile(metadataFile)
	c.Assert(err, qt.IsNil)
}

func TestEscapeBytes(t *testing.T) {
	c := qt.New(t)

	tests := []struct {
		v   []byte
		exp []byte
	}{
		{[]byte("simple"), []byte("simple")},
		{[]byte(`simplers's "world"`), []byte(`simplers\'s \"world\"`)},
		{[]byte("\x00'\"\b\n\r"), []byte(`\0\'\"\b\n\r`)},
		{[]byte("\t\x1A\\"), []byte(`\t\Z\\`)},
	}
	for _, tt := range tests {
		got := escapeBytes(tt.v)
		want := tt.exp

		c.Assert(want, qt.DeepEquals, got)
	}
}

func TestQuoteIdentifier(t *testing.T) {
	c := qt.New(t)

	c.Assert(quoteIdentifier("simple"), qt.Equals, "`simple`")
	c.Assert(quoteIdentifier("customer_report`$probe"), qt.Equals, "`customer_report``$probe`")
	c.Assert(quoteIdentifier("display`name"), qt.Equals, "`display``name`")
}

func TestQuoteStringLiteral(t *testing.T) {
	c := qt.New(t)

	c.Assert(quoteStringLiteral("simple"), qt.Equals, "'simple'")
	c.Assert(quoteStringLiteral("test'db"), qt.Equals, "'test''db'")
}

func TestDumperEscapesDiscoveredIdentifiers(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)
	database := "test`db"
	table := "customer_report`$probe"
	column := "display`name"

	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: column, Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("ok"))},
		},
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte(table)),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `customer_report``$probe` (`display``name` varchar(255)) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Tables_in_test`db", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte(table))},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow(column, ""),
		},
	}

	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show create table .*", schemaResult)
	fakedbs.AddQueryPattern("show tables from .*", tablesResult)
	fakedbs.AddQueryPattern("select table_name .* from information_schema.tables .*", viewsResult)
	fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
	fakedbs.AddQueryPattern("select .* from .*", selectResult)
	fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})

	cfg := &Config{
		Database:      database,
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		SessionVars:   []string{"SET @@radon_streaming_fetch='ON'"},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	c.Assert(fakedbs.GetQueryCalledNum("SHOW TABLES FROM `test``db`"), qt.Equals, 1)
	c.Assert(fakedbs.GetQueryCalledNum("SHOW CREATE TABLE `test``db`.`customer_report``$probe`"), qt.Equals, 1)
	c.Assert(fakedbs.GetQueryCalledNum("SHOW FIELDS FROM `customer_report``$probe`"), qt.Equals, 1)
	c.Assert(fakedbs.GetQueryCalledNum("SELECT `display``name` FROM `test``db`.`customer_report``$probe` "), qt.Equals, 1)

	dat, err := os.ReadFile(cfg.Outdir + "/" + database + "." + table + ".00001.sql")
	c.Assert(err, qt.IsNil)
	c.Assert(string(dat), qt.Contains, "INSERT INTO `customer_report``$probe`(`display``name`) VALUES")
}

func TestDumperColumnIncludes(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	// Result with only id and name columns (filtered from full set)
	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "id", Type: querypb.Type_INT32},
			{Name: "name", Type: querypb.Type_VARCHAR},
		},
		Rows: make([][]sqltypes.Value, 0, 256),
	}

	for i := 0; i < 100; i++ {
		row := []sqltypes.Value{
			sqltypes.MakeTrusted(querypb.Type_INT32, []byte("42")),
			sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("testuser")),
		}
		selectResult.Rows = append(selectResult.Rows, row)
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("users")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `users` (`id` int, `name` varchar(255), `email` varchar(255), `password` varchar(255)) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Tables_in_test", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("users"))},
		},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{},
	}

	// Fields result includes all columns, but only id and name should be dumped
	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("id", ""),
			testRow("name", ""),
			testRow("email", ""),
			testRow("password", ""),
		},
	}

	// fakedbs setup
	{
		fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
		fakedbs.AddQueryPattern("show create table .*", schemaResult)
		fakedbs.AddQueryPattern("show tables from .*", tablesResult)
		fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
		fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
		// The SELECT should only include id and name columns
		fakedbs.AddQueryPattern("select `id`, `name` from `test`\\.`users` .*", selectResult)
		fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})
	}

	cfg := &Config{
		Database:      "test",
		Table:         "users",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       16,
		StmtSize:      10000,
		IntervalMs:    500,
		// Only include id and name columns for the users table
		ColumnIncludes: map[string]map[string]bool{
			"users": {
				"id":   true,
				"name": true,
			},
		},
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	// Verify the output contains only the specified columns
	dat, err := os.ReadFile(cfg.Outdir + "/test.users.00001.sql")
	c.Assert(err, qt.IsNil)

	// Should have INSERT with only id and name
	c.Assert(string(dat), qt.Contains, "INSERT INTO `users`(`id`,`name`)")
	// Should NOT have email or password columns
	c.Assert(strings.Contains(string(dat), "email"), qt.IsFalse)
	c.Assert(strings.Contains(string(dat), "password"), qt.IsFalse)
}

func TestDumper_OutputFormats(t *testing.T) {
	const numTestRows = 100

	type dumpRow struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Value string `json:"value"`
	}

	tests := []struct {
		format string
		verify func(c *qt.C, data string)
	}{
		{
			format: "json",
			verify: func(c *qt.C, data string) {
				lines := strings.Split(strings.TrimSpace(data), "\n")
				c.Assert(len(lines), qt.Equals, numTestRows)

				for _, line := range lines {
					var row dumpRow
					err := json.Unmarshal([]byte(line), &row)
					c.Assert(err, qt.IsNil)
					c.Assert(row.ID, qt.Equals, "42")
					c.Assert(row.Name, qt.Equals, "test")
					c.Assert(row.Value, qt.Equals, "123.45")
				}
			},
		},
		{
			format: "csv",
			verify: func(c *qt.C, data string) {
				reader := csv.NewReader(strings.NewReader(data))
				records, err := reader.ReadAll()
				c.Assert(err, qt.IsNil)
				c.Assert(len(records), qt.Equals, numTestRows+1) // header + data rows

				c.Assert(records[0], qt.DeepEquals, []string{"id", "name", "value"})

				for i := 1; i < len(records); i++ {
					c.Assert(records[i], qt.DeepEquals, []string{"42", "test", "123.45"})
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(strings.ToUpper(tt.format), func(t *testing.T) {
			c := qt.New(t)

			fakedbs := newMockMySQLHandler()
			address := startMockMySQLServer(t, fakedbs)

			selectResult := &sqltypes.Result{
				Fields: []*querypb.Field{
					{Name: "id", Type: querypb.Type_INT32},
					{Name: "name", Type: querypb.Type_VARCHAR},
					{Name: "value", Type: querypb.Type_DECIMAL},
				},
				Rows: make([][]sqltypes.Value, 0, 256),
			}

			for range numTestRows {
				row := []sqltypes.Value{
					sqltypes.MakeTrusted(querypb.Type_INT32, []byte("42")),
					sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("test")),
					sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("123.45")),
				}
				selectResult.Rows = append(selectResult.Rows, row)
			}

			schemaResult := &sqltypes.Result{
				Fields: []*querypb.Field{
					{Name: "Table", Type: querypb.Type_VARCHAR},
					{Name: "Create Table", Type: querypb.Type_VARCHAR},
				},
				Rows: [][]sqltypes.Value{
					{
						sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
						sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `t1` (`id` int)")),
					},
				},
			}

			tablesResult := &sqltypes.Result{
				Fields: []*querypb.Field{
					{Name: "Tables_in_test", Type: querypb.Type_VARCHAR},
				},
				Rows: [][]sqltypes.Value{
					{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1"))},
				},
			}

			viewsResult := &sqltypes.Result{
				Fields: []*querypb.Field{
					{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR},
				},
				Rows: [][]sqltypes.Value{},
			}

			fieldsResult := &sqltypes.Result{
				Fields: []*querypb.Field{
					{Name: "Field", Type: querypb.Type_VARCHAR},
					{Name: "Type", Type: querypb.Type_VARCHAR},
					{Name: "Null", Type: querypb.Type_VARCHAR},
					{Name: "Key", Type: querypb.Type_VARCHAR},
					{Name: "Default", Type: querypb.Type_VARCHAR},
					{Name: "Extra", Type: querypb.Type_VARCHAR},
				},
				Rows: [][]sqltypes.Value{
					testRow("id", ""),
					testRow("name", ""),
					testRow("value", ""),
				},
			}

			fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
			fakedbs.AddQueryPattern("show create table .*", schemaResult)
			fakedbs.AddQueryPattern("show tables from .*", tablesResult)
			fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
			fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
			fakedbs.AddQueryPattern("select .* from `test`\\..* .*", selectResult)

			cfg := &Config{
				Database:      "test",
				Outdir:        c.TempDir(),
				User:          "mock",
				Password:      "mock",
				Address:       address,
				ChunksizeInMB: 1,
				Threads:       16,
				StmtSize:      10000,
				IntervalMs:    500,
				OutputFormat:  tt.format,
			}

			d, err := NewDumper(cfg)
			c.Assert(err, qt.IsNil)

			err = d.Run(context.Background())
			c.Assert(err, qt.IsNil)

			dat, err := os.ReadFile(cfg.Outdir + "/test.t1.00001." + tt.format)
			c.Assert(err, qt.IsNil)

			tt.verify(c, string(dat))
		})
	}
}

func TestDumperLargeMultiPacketRow(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	// >16 MiB first column forces multi-packet MySQL reassembly and a leading 0xfe
	// length-encoded integer byte.
	largePayload := strings.Repeat("x", (1<<24)+1024)
	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "payload", Type: querypb.Type_TEXT},
			{Name: "id", Type: querypb.Type_INT32},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_TEXT, []byte(largePayload)),
				sqltypes.MakeTrusted(querypb.Type_INT32, []byte("1")),
			},
			{
				sqltypes.MakeTrusted(querypb.Type_TEXT, []byte("trailing")),
				sqltypes.MakeTrusted(querypb.Type_INT32, []byte("2")),
			},
		},
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("big")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `big` (`payload` longtext, `id` int) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "Tables_in_test", Type: querypb.Type_VARCHAR}},
		Rows:   [][]sqltypes.Value{{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("big"))}},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR}},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("payload", ""),
			testRow("id", ""),
		},
	}

	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show create table .*", schemaResult)
	fakedbs.AddQueryPattern("show tables from .*", tablesResult)
	fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
	fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
	fakedbs.AddQueryPattern("select .* from `test`\\.`big` .*", selectResult)

	cfg := &Config{
		Database:      "test",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 128,
		Threads:       1,
		StmtSize:      1000000,
		IntervalMs:    500,
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat, err := os.ReadFile(cfg.Outdir + "/test.big.00001.sql")
	c.Assert(err, qt.IsNil)
	c.Assert(string(dat), qt.Contains, `("`+largePayload+`",1)`)
	c.Assert(string(dat), qt.Contains, `("trailing",2)`)
}

func TestDumperSQLQuotingByColumnType(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	selectResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "u64", Type: querypb.Type_UINT64, Flags: uint32(querypb.MySqlFlag_UNSIGNED_FLAG)},
			{Name: "flt", Type: querypb.Type_FLOAT32},
			{Name: "dbl", Type: querypb.Type_FLOAT64},
			{Name: "dec", Type: querypb.Type_DECIMAL},
			{Name: "yr", Type: querypb.Type_YEAR},
			{Name: "js", Type: querypb.Type_JSON},
			{Name: "bin", Type: querypb.Type_VARBINARY, Charset: 63},
			{Name: "empty_str", Type: querypb.Type_VARCHAR},
			{Name: "null_col", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_UINT64, []byte("18446744073709551615")),
				sqltypes.MakeTrusted(querypb.Type_FLOAT32, []byte("1.5")),
				sqltypes.MakeTrusted(querypb.Type_FLOAT64, []byte("2.25")),
				sqltypes.MakeTrusted(querypb.Type_DECIMAL, []byte("99.95")),
				sqltypes.MakeTrusted(querypb.Type_YEAR, []byte("2026")),
				sqltypes.MakeTrusted(querypb.Type_JSON, []byte(`{"a":1}`)),
				sqltypes.MakeTrusted(querypb.Type_VARBINARY, []byte("a\x00b")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("")),
				sqltypes.NULL,
			},
		},
	}

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("types")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("CREATE TABLE `types` (`u64` bigint unsigned) ENGINE=InnoDB")),
			},
		},
	}

	tablesResult := &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "Tables_in_test", Type: querypb.Type_VARCHAR}},
		Rows:   [][]sqltypes.Value{{sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("types"))}},
	}

	viewsResult := &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "TABLE_NAME", Type: querypb.Type_VARCHAR}},
	}

	fieldsResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Field", Type: querypb.Type_VARCHAR},
			{Name: "Type", Type: querypb.Type_VARCHAR},
			{Name: "Null", Type: querypb.Type_VARCHAR},
			{Name: "Key", Type: querypb.Type_VARCHAR},
			{Name: "Default", Type: querypb.Type_VARCHAR},
			{Name: "Extra", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			testRow("u64", ""),
			testRow("flt", ""),
			testRow("dbl", ""),
			testRow("dec", ""),
			testRow("yr", ""),
			testRow("js", ""),
			testRow("bin", ""),
			testRow("empty_str", ""),
			testRow("null_col", ""),
		},
	}

	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show create table .*", schemaResult)
	fakedbs.AddQueryPattern("show tables from .*", tablesResult)
	fakedbs.AddQueryPattern("select table_name .* from information_schema.tables .*", viewsResult)
	fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
	fakedbs.AddQueryPattern("select .* from `test`\\.`types` .*", selectResult)

	cfg := &Config{
		Database:      "test",
		Outdir:        c.TempDir(),
		User:          "mock",
		Password:      "mock",
		Address:       address,
		ChunksizeInMB: 1,
		Threads:       1,
		StmtSize:      10000,
		IntervalMs:    500,
	}

	d, err := NewDumper(cfg)
	c.Assert(err, qt.IsNil)

	err = d.Run(context.Background())
	c.Assert(err, qt.IsNil)

	dat, err := os.ReadFile(cfg.Outdir + "/test.types.00001.sql")
	c.Assert(err, qt.IsNil)
	c.Assert(string(dat), qt.Contains, `(18446744073709551615,1.5,2.25,99.95,2026,"{\"a\":1}","a\0b","",NULL)`)
}
