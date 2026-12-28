package dumper

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/planetscale/cli/internal/cmdutil"
	"vitess.io/vitess/go/sqltypes"
	querypb "vitess.io/vitess/go/vt/proto/query"
)

type errCloseRows struct {
	columnTypes  []string
	row          []sql.RawBytes
	rowSent      bool
	iterErr      error
	closeErr     error
	rowValuesErr error
	closeCalled  bool
}

func (r *errCloseRows) ColumnTypes() ([]string, error) {
	return r.columnTypes, nil
}

func (r *errCloseRows) Next() bool {
	if r.rowSent {
		return false
	}
	r.rowSent = true
	return true
}

func (r *errCloseRows) RowValues() ([]sql.RawBytes, error) {
	if r.rowValuesErr != nil {
		return nil, r.rowValuesErr
	}
	return r.row, nil
}

func (r *errCloseRows) Err() error {
	return r.iterErr
}

func (r *errCloseRows) Close() error {
	r.closeCalled = true
	return r.closeErr
}

type staticRows struct {
	columnTypes []string
	rows        [][]sql.RawBytes
	idx         int
}

func (r *staticRows) ColumnTypes() ([]string, error) { return r.columnTypes, nil }
func (r *staticRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}
func (r *staticRows) RowValues() ([]sql.RawBytes, error) { return r.rows[r.idx-1], nil }
func (r *staticRows) Err() error                         { return nil }
func (r *staticRows) Close() error                       { return nil }

type fakeConn struct {
	fieldsRows [][]sql.RawBytes
	streamRows RowCursor
}

func (f *fakeConn) Exec(string) error { return nil }

func (f *fakeConn) Query(query string) (RowCursor, error) {
	if strings.HasPrefix(strings.ToUpper(query), "SHOW FIELDS") {
		return &staticRows{rows: f.fieldsRows}, nil
	}
	return f.streamRows, nil
}

func (f *fakeConn) Close() error { return nil }

func fakeFieldRow(name, extra string) []sql.RawBytes {
	return []sql.RawBytes{
		sql.RawBytes(name),
		sql.RawBytes("varchar(255)"),
		sql.RawBytes("YES"),
		sql.RawBytes(""),
		nil,
		sql.RawBytes(extra),
	}
}

func TestDumpTableReportsCursorCloseError(t *testing.T) {
	c := qt.New(t)

	closeErr := errors.New("unexpected EOF")
	conn := &Connection{
		ID: 0,
		client: &fakeConn{
			fieldsRows: [][]sql.RawBytes{fakeFieldRow("id", "")},
			streamRows: &errCloseRows{
				columnTypes: []string{"INT"},
				row:         []sql.RawBytes{sql.RawBytes("1")},
				closeErr:    closeErr,
			},
		},
	}

	cfg := NewDefaultConfig()
	cfg.Outdir = c.TempDir()
	cfg.ChunksizeInMB = 128
	cfg.StmtSize = 1000000

	d := &Dumper{
		cfg: cfg,
		log: cmdutil.NewZapLogger(false),
	}

	err := d.dumpTable(context.Background(), conn, "test", "t1")
	c.Assert(err, qt.ErrorIs, closeErr)
}

func TestDumpTableReportsCursorIterError(t *testing.T) {
	c := qt.New(t)

	iterErr := errors.New("mid-stream disconnect")
	rows := &errCloseRows{
		columnTypes: []string{"INT"},
		row:         []sql.RawBytes{sql.RawBytes("1")},
		iterErr:     iterErr,
	}
	conn := &Connection{
		ID: 0,
		client: &fakeConn{
			fieldsRows: [][]sql.RawBytes{fakeFieldRow("id", "")},
			streamRows: rows,
		},
	}

	cfg := NewDefaultConfig()
	cfg.Outdir = c.TempDir()
	cfg.ChunksizeInMB = 128
	cfg.StmtSize = 1000000

	d := &Dumper{
		cfg: cfg,
		log: cmdutil.NewZapLogger(false),
	}

	err := d.dumpTable(context.Background(), conn, "test", "t1")
	c.Assert(err, qt.ErrorIs, iterErr)
	c.Assert(rows.closeCalled, qt.IsTrue)
}

func TestDumpTableClosesCursorOnRowValuesError(t *testing.T) {
	c := qt.New(t)

	rowErr := errors.New("row decode failed")
	rows := &errCloseRows{
		columnTypes:  []string{"INT"},
		rowValuesErr: rowErr,
		closeErr:     errors.New("should not mask row error"),
	}

	conn := &Connection{
		ID: 0,
		client: &fakeConn{
			fieldsRows: [][]sql.RawBytes{fakeFieldRow("id", "")},
			streamRows: rows,
		},
	}

	cfg := NewDefaultConfig()
	cfg.Outdir = c.TempDir()
	cfg.ChunksizeInMB = 128
	cfg.StmtSize = 1000000

	d := &Dumper{
		cfg: cfg,
		log: cmdutil.NewZapLogger(false),
	}

	err := d.dumpTable(context.Background(), conn, "test", "t1")
	c.Assert(err, qt.ErrorIs, rowErr)
	c.Assert(rows.closeCalled, qt.IsTrue)
}

func TestRunReturnsDumpError(t *testing.T) {
	c := qt.New(t)

	fakedbs := newMockMySQLHandler()
	address := startMockMySQLServer(t, fakedbs)

	schemaResult := &sqltypes.Result{
		Fields: []*querypb.Field{
			{Name: "Table", Type: querypb.Type_VARCHAR},
			{Name: "Create Table", Type: querypb.Type_VARCHAR},
		},
		Rows: [][]sqltypes.Value{
			{
				sqltypes.MakeTrusted(querypb.Type_VARCHAR, []byte("t1")),
				sqltypes.MakeTrusted(querypb.Type_VARCHAR,
					[]byte("CREATE TABLE `t1` (`id` int) ENGINE=InnoDB")),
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
		},
	}

	dumpErr := errors.New("closed network connection")
	fakedbs.AddQueryPattern("use .*", &sqltypes.Result{})
	fakedbs.AddQueryPattern("show create table .*", schemaResult)
	fakedbs.AddQueryPattern("show tables from .*", tablesResult)
	fakedbs.AddQueryPattern("select table_name \n\t\t\t from information_schema.tables \n\t\t\t where table_schema like 'test' \n\t\t\t and table_type = 'view'\n\t\t\t", viewsResult)
	fakedbs.AddQueryPattern("show fields from .*", fieldsResult)
	fakedbs.AddQueryErrorPattern("select .* from `test`\\.`t1` .*", dumpErr)
	fakedbs.AddQueryPattern("set .*", &sqltypes.Result{})

	cfg := &Config{
		Database:      "test",
		Table:         "t1",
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
	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "closed network connection")
}
