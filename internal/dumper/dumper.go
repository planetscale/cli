package dumper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/printer"
	"golang.org/x/sync/errgroup"

	"go.uber.org/zap"
)

// https://github.com/vitessio/vitess/blob/7dd3c6b550eecc1b6a3beb685763f2cb7b6e2c17/go/vt/schema/name.go#L33
const VITESS_GHOST_TABLE_REGEX = "_vt_([a-zA-Z0-9]{3})_([0-f]{32})_([0-9]{14})_"

// Config describes the settings to dump from a database.
type Config struct {
	User                      string
	Password                  string
	Address                   string
	ToUser                    string
	ToPassword                string
	ToAddress                 string
	ToDatabase                string
	ToEngine                  string
	Database                  string
	DatabaseRegexp            string
	DatabaseInvertRegexp      bool
	Shard                     string
	Table                     string
	Outdir                    string
	OutputFormat              string
	SessionVars               []string
	Threads                   int
	ChunksizeInMB             int
	StmtSize                  int
	Allbytes                  uint64
	Allrows                   uint64
	OverwriteTables           bool
	SchemaOnly                bool
	DataOnly                  bool
	ShowDetails               bool
	StartingTable             string
	EndingTable               string
	AllowDifferentDestination bool
	MaxQuerySize              int
	Wheres                    map[string]string
	Selects                   map[string]map[string]string
	Filters                   map[string]map[string]string
	ColumnIncludes            map[string]map[string]bool

	// Interval in millisecond.
	IntervalMs int
	Debug      bool
	Printer    *printer.Printer
}

func NewDefaultConfig() *Config {
	return &Config{
		Threads:      1,
		OutputFormat: "sql",
	}
}

type Dumper struct {
	cfg *Config
	log *zap.Logger
}

func NewDumper(cfg *Config) (*Dumper, error) {
	return &Dumper{
		cfg: cfg,
		log: cmdutil.NewZapLogger(cfg.Debug),
	}, nil
}

type dumpContext struct {
	fieldNames []string
	selfields  []string
	where      string
}

func (d *Dumper) Run(ctx context.Context) error {
	if err := writeDumpMetadata(d.cfg.Outdir, dumpMetadata{Version: dumpMetadataVersion}); err != nil {
		return fmt.Errorf("mark dump incomplete: %w", err)
	}

	// dumpTableSchema runs against initPool, so it needs --shard's USE pin in SessionVars too.
	initPool, err := NewPool(d.log, d.cfg.Threads, d.cfg.Address, d.cfg.User, d.cfg.Password, d.cfg.SessionVars, "")
	if err != nil {
		return err
	}
	defer initPool.Close()

	// database.
	conn := initPool.Get()
	var databases []string
	t := time.Now()
	if d.cfg.DatabaseRegexp != "" {
		r := regexp.MustCompile(d.cfg.DatabaseRegexp)
		databases, err = d.filterDatabases(conn, r, d.cfg.DatabaseInvertRegexp)
		if err != nil {
			return err
		}
	} else {
		if d.cfg.Database != "" {
			databases = strings.Split(d.cfg.Database, ",")
		} else {
			databases, err = d.allDatabases(conn)
			if err != nil {
				return err
			}
		}
	}

	tables := make([][]string, len(databases))
	views := make([]map[string]bool, len(databases))
	for i, database := range databases {
		if d.cfg.Table != "" {
			tables[i] = strings.Split(d.cfg.Table, ",")
		} else {
			tables[i], err = d.allTables(conn, database)

			if err != nil {
				return err
			}

			views[i], err = d.allViews(conn, database)

			if err != nil {
				return err
			}
		}
	}
	initPool.Put(conn)

	// Adding the context here helps down below if a query issue is encountered to prevent further processing:
	eg, egCtx := errgroup.WithContext(ctx)
	for i, database := range databases {
		pool, err := NewPool(d.log, d.cfg.Threads/len(databases), d.cfg.Address, d.cfg.User, d.cfg.Password, d.cfg.SessionVars, database)
		if err != nil {
			return err
		}

		defer pool.Close()
		for _, table := range tables[i] {
			// Skip vitess ghost tables
			if regexp.MustCompile(VITESS_GHOST_TABLE_REGEX).MatchString(table) {
				continue
			}

			// Allows for quicker exit when using Ctrl+C at the Terminal:
			if egCtx.Err() != nil {
				return egCtx.Err()
			}

			conn := initPool.Get()
			err := d.dumpTableSchema(conn, database, table, views[i])
			if err != nil {
				return err
			}

			initPool.Put(conn)

			if _, ok := views[i][table]; ok {
				// If we just processed a view we don't want to dump it so the next part is skipped:
				continue
			}

			// Skip data dumping if schema-only mode is enabled
			if d.cfg.SchemaOnly {
				continue
			}

			conn = pool.Get()

			eg.Go(func() error {
				defer pool.Put(conn)

				if egCtx.Err() != nil {
					return egCtx.Err()
				}

				d.log.Info(
					"dumping table ...",
					zap.String("database", database),
					zap.String("table", table),
					zap.Int("thread_conn_id", conn.ID),
				)

				if err := d.dumpTable(ctx, conn, database, table); err != nil {
					d.log.Error("error dumping table", zap.Error(err))
					return err
				}

				return nil
			})
		}
	}

	tick := time.NewTicker(time.Millisecond * time.Duration(d.cfg.IntervalMs))
	defer tick.Stop()
	go func() {
		for range tick.C {
			diff := time.Since(t).Seconds()
			allbytesMB := float64(atomic.LoadUint64(&d.cfg.Allbytes) / 1024 / 1024)
			allrows := atomic.LoadUint64(&d.cfg.Allrows)
			rates := allbytesMB / diff
			d.log.Info(
				"dumping rates ...",
				zap.Float64("allbytes", allbytesMB),
				zap.Uint64("allrows", allrows),
				zap.Float64("time_sec", diff),
				zap.Float64("rates_mb_sec", rates),
			)
		}
	}()

	elapsed := time.Since(t)

	if err := eg.Wait(); err != nil {
		d.log.Error("error dumping", zap.Error(err))
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := finishDump(d.cfg.Outdir); err != nil {
		return fmt.Errorf("record completed dump: %w", err)
	}

	d.log.Info(
		"dumping all done",
		zap.Duration("elapsed_time", elapsed),
		zap.Uint64("allrows", d.cfg.Allrows),
		zap.Uint64("allbytes", d.cfg.Allbytes),
		zap.Float64("rate_mb_seconds", (float64(d.cfg.Allbytes/1024/1024)/elapsed.Seconds())),
	)
	return nil
}

func (d *Dumper) dumpTableSchema(conn *Connection, database string, table string, views map[string]bool) error {
	rows, err := conn.Fetch(fmt.Sprintf("SHOW CREATE TABLE %s.%s", quoteIdentifier(database), quoteIdentifier(table)))
	if err != nil {
		return err
	}

	schema := rows[0][1] + ";\n"

	file, err := dumpOutputPath(d.cfg.Outdir, database, table, "-schema.sql")
	if _, ok := views[table]; ok {
		file, err = dumpOutputPath(d.cfg.Outdir, database, table, "-schema-view.sql")
	}
	if err != nil {
		return err
	}

	err = writeFile(file, schema)
	if err != nil {
		return err
	}

	d.log.Info("dumping table database schema...", zap.String("database", database), zap.String("table", table))
	return nil
}

// Dump a table in the configured output format
func (d *Dumper) dumpTable(ctx context.Context, conn *Connection, database string, table string) (err error) {
	var writer TableWriter

	switch d.cfg.OutputFormat {
	case "json":
		writer = newJSONWriter(d.cfg)
	case "csv":
		writer = newCSVWriter(d.cfg)
	default:
		writer = newSQLWriter(d.cfg, table)
	}

	dumpCtx, err := d.tableDumpContext(conn, table)
	if err != nil {
		return err
	}

	cursor, err := conn.StreamFetch(fmt.Sprintf("SELECT %s FROM %s.%s %s", strings.Join(dumpCtx.selfields, ", "), quoteIdentifier(database), quoteIdentifier(table), dumpCtx.where))
	if err != nil {
		return err
	}
	// Always close the stream so pooled connections are not left mid-result-set.
	// Preserve the primary error; only surface Close failures when the dump otherwise succeeded.
	closed := false
	defer func() {
		if closed {
			return
		}
		if cerr := cursor.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	columnTypes, err := cursor.ColumnTypes()
	if err != nil {
		return err
	}

	if err := writer.Initialize(dumpCtx.fieldNames, columnTypes); err != nil {
		return err
	}

	var allBytes uint64
	var allRows uint64
	fileNo := 1
	for cursor.Next() {
		row, rowErr := cursor.RowValues()
		if rowErr != nil {
			err = rowErr
			return err
		}

		// Allows for quicker exit when using Ctrl+C at the Terminal:
		if ctx.Err() != nil {
			err = ctx.Err()
			return err
		}

		bytesAdded, writeErr := writer.WriteRow(row)
		if writeErr != nil {
			err = writeErr
			return err
		}

		allRows++
		allBytes += uint64(bytesAdded)
		atomic.AddUint64(&d.cfg.Allbytes, uint64(bytesAdded))
		atomic.AddUint64(&d.cfg.Allrows, 1)

		if writer.ShouldFlush() {
			if flushErr := writer.Flush(d.cfg.Outdir, database, table, fileNo); flushErr != nil {
				err = flushErr
				return err
			}

			d.log.Info(
				"dumping table ...",
				zap.String("database", database),
				zap.String("table", table),
				zap.Uint64("rows", allRows),
				zap.Any("bytes_mb", (allBytes/1024/1024)),
				zap.Int("part", fileNo),
				zap.Int("thread_conn_id", conn.ID),
			)

			fileNo++
		}
	}

	if err = cursor.Err(); err != nil {
		return err
	}

	if err = writer.Close(d.cfg.Outdir, database, table, fileNo); err != nil {
		return err
	}

	// Close before the success log so a stream/network error is not preceded by "done".
	cerr := cursor.Close()
	closed = true
	if cerr != nil {
		err = cerr
		return err
	}

	d.log.Info(
		"dumping table done...",
		zap.String("database", database),
		zap.String("table", table),
		zap.Uint64("all_rows", allRows),
		zap.Any("all_bytes", (allBytes/1024/1024)),
		zap.Int("thread_conn_id", conn.ID),
	)
	return nil
}

func (d *Dumper) tableDumpContext(conn *Connection, table string) (*dumpContext, error) {
	ctx := &dumpContext{}

	flds, err := d.dumpableFieldNames(conn, table)
	if err != nil {
		return nil, err
	}

	ctx.fieldNames = make([]string, 0)
	ctx.selfields = make([]string, 0)

	// Check if we have column inclusion filters for this table
	includeFilter := d.cfg.ColumnIncludes[table]
	hasIncludeFilter := len(includeFilter) > 0

	for _, name := range flds {
		d.log.Debug("dump", zap.Any("filters", d.cfg.Filters), zap.String("table", table), zap.String("field_name", name))

		// If include filter is specified, only include listed columns
		if hasIncludeFilter && !includeFilter[name] {
			continue
		}

		if _, ok := d.cfg.Filters[table][name]; ok {
			continue
		}

		ctx.fieldNames = append(ctx.fieldNames, name)
		replacement, ok := d.cfg.Selects[table][name]
		if ok {
			ctx.selfields = append(ctx.selfields, fmt.Sprintf("%s AS %s", replacement, quoteIdentifier(name)))
		} else {
			ctx.selfields = append(ctx.selfields, quoteIdentifier(name))
		}
	}

	// Validate that at least one column was included when using include filter
	if hasIncludeFilter && len(ctx.fieldNames) == 0 {
		return nil, fmt.Errorf("no valid columns found for table %q with column filter (available columns: %v)", table, flds)
	}

	if v, ok := d.cfg.Wheres[table]; ok {
		ctx.where = fmt.Sprintf(" WHERE %v", v)
	}

	return ctx, nil
}

func (d *Dumper) allTables(conn *Connection, database string) ([]string, error) {
	rows, err := conn.Fetch(fmt.Sprintf("SHOW TABLES FROM %s", quoteIdentifier(database)))
	if err != nil {
		return nil, err
	}

	tables := make([]string, 0, 128)
	for _, t := range rows {
		tables = append(tables, t[0])
	}
	return tables, nil
}

func (d *Dumper) allViews(conn *Connection, database string) (map[string]bool, error) {
	query := "SELECT TABLE_NAME \n" +
		"\t\t\t FROM information_schema.TABLES \n" +
		"\t\t\t WHERE TABLE_SCHEMA LIKE %s \n" +
		"\t\t\t AND TABLE_TYPE = 'VIEW'\n" +
		"\t\t\t"
	rows, err := conn.Fetch(fmt.Sprintf(query, quoteStringLiteral(database)))
	if err != nil {
		return nil, err
	}

	views := make(map[string]bool)
	for _, t := range rows {
		views[t[0]] = true
	}
	return views, nil
}

func (d *Dumper) allDatabases(conn *Connection) ([]string, error) {
	rows, err := conn.Fetch("SHOW DATABASES")
	if err != nil {
		return nil, err
	}

	databases := make([]string, 0, 128)
	for _, t := range rows {
		databases = append(databases, t[0])
	}
	return databases, nil
}

func (d *Dumper) filterDatabases(conn *Connection, filter *regexp.Regexp, invert bool) ([]string, error) {
	rows, err := conn.Fetch("SHOW DATABASES")
	if err != nil {
		return nil, err
	}

	databases := make([]string, 0, 128)
	for _, t := range rows {
		if (!invert && filter.MatchString(t[0])) || (invert && !filter.MatchString(t[0])) {
			databases = append(databases, t[0])
		}
	}
	return databases, nil
}

// dumpableFieldNames returns a slice that contains valid field names for the dump.
func (d *Dumper) dumpableFieldNames(conn *Connection, table string) ([]string, error) {
	rows, err := conn.Fetch(fmt.Sprintf("SHOW FIELDS FROM %s", quoteIdentifier(table)))
	if err != nil {
		return nil, err
	}

	fields := make([]string, 0, len(rows))
	for _, t := range rows {
		if len(t) != 6 {
			return nil, fmt.Errorf("error fetching fields, expecting to have 6 columns, have: %d", len(t))
		}

		name := t[0]
		extra := t[5]

		// Can be either "VIRTUAL GENERATED" or "STORED GENERATED"
		// https://dev.mysql.com/doc/refman/8.0/en/show-columns.html
		if strings.Contains(extra, "VIRTUAL GENERATED") || strings.Contains(extra, "STORED GENERATED") {
			// Skip generated columns
			continue
		} else {
			fields = append(fields, name)
		}
	}

	return fields, nil
}

func dumpOutputPath(outdir, database, table, suffix string) (string, error) {
	db, err := sanitizeDumpComponent(database)
	if err != nil {
		return "", err
	}
	tbl, err := sanitizeDumpComponent(table)
	if err != nil {
		return "", err
	}
	return filepath.Join(outdir, db+"."+tbl+suffix), nil
}

func sanitizeDumpComponent(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("dump path component cannot be empty")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\:`) || filepath.Base(name) != name {
		return "", fmt.Errorf("dump path component %q is not a safe file name", name)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("dump path component %q contains a control character", name)
		}
	}
	return name, nil
}

// writeFile used to write datas to file.
func writeFile(file string, data string) error {
	flag := os.O_RDWR | os.O_TRUNC
	if _, err := os.Stat(file); os.IsNotExist(err) {
		flag |= os.O_CREATE
	}
	f, err := os.OpenFile(file, flag, 0o644)
	if err != nil {
		return err
	}
	n, err := f.WriteString(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return closeErr
}

func quoteIdentifier(identifier string) string {
	return "`" + strings.ReplaceAll(identifier, "`", "``") + "`"
}

func quoteStringLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// escapeBytes used to escape the literal byte.
// See https://dev.mysql.com/doc/refman/5.7/en/string-literals.html
// for more information on how to escape string literals in MySQL.
func escapeBytes(data []byte) []byte {
	var buf bytes.Buffer
	for _, b := range data {
		switch b {
		case 0:
			buf.WriteString(`\0`)
		case '\'':
			buf.WriteString(`\'`)
		case '"':
			buf.WriteString(`\"`)
		case '\b':
			buf.WriteString(`\b`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case 0x1A:
			buf.WriteString(`\Z`)
		case '\\':
			buf.WriteString(`\\`)
		default:
			buf.WriteByte(b)
		}
	}
	return buf.Bytes()
}
