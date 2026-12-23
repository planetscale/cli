package dumper

import (
	"database/sql"
	"fmt"
	"strings"
)

type sqlWriter struct {
	cfg         *Config
	table       string
	fields      []string
	numericCols []bool
	rows        []string
	inserts     []string
	stmtsize    int
	chunkbytes  int
}

func newSQLWriter(cfg *Config, table string) *sqlWriter {
	return &sqlWriter{
		cfg:     cfg,
		table:   quoteIdentifier(table),
		rows:    make([]string, 0, 256),
		inserts: make([]string, 0, 256),
	}
}

func (w *sqlWriter) Initialize(fieldNames []string, columnTypes []string) error {
	w.fields = make([]string, len(fieldNames))
	for i, name := range fieldNames {
		w.fields[i] = quoteIdentifier(name)
	}
	w.numericCols = make([]bool, len(columnTypes))
	for i, dbType := range columnTypes {
		w.numericCols[i] = isNumericType(dbType)
	}
	return nil
}

func isNumericType(dbType string) bool {
	switch dbType {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT",
		"UNSIGNED TINYINT", "UNSIGNED SMALLINT", "UNSIGNED MEDIUMINT", "UNSIGNED INT", "UNSIGNED BIGINT",
		"YEAR", "FLOAT", "DOUBLE", "DECIMAL":
		return true
	default:
		return false
	}
}

func (w *sqlWriter) WriteRow(row []sql.RawBytes) (int, error) {
	if len(row) != len(w.numericCols) {
		return 0, fmt.Errorf("row column count (%d) does not match column type count (%d)", len(row), len(w.numericCols))
	}
	values := make([]string, 0, len(row))
	for i, v := range row {
		if v == nil {
			values = append(values, "NULL")
		} else if w.numericCols[i] {
			values = append(values, string(v))
		} else {
			values = append(values, fmt.Sprintf("\"%s\"", escapeBytes(v)))
		}
	}
	r := "(" + strings.Join(values, ",") + ")"
	w.rows = append(w.rows, r)

	rowBytes := len(r)
	w.stmtsize += rowBytes
	w.chunkbytes += rowBytes

	if w.stmtsize >= w.cfg.StmtSize {
		w.appendInsert()
	}

	return rowBytes, nil
}

func (w *sqlWriter) ShouldFlush() bool {
	return (w.chunkbytes / 1024 / 1024) >= w.cfg.ChunksizeInMB
}

// appendInsert turns the buffered rows into an INSERT statement.
func (w *sqlWriter) appendInsert() {
	insertone := fmt.Sprintf("INSERT INTO %s(%s) VALUES\n%s", w.table, strings.Join(w.fields, ","), strings.Join(w.rows, ",\n"))
	w.inserts = append(w.inserts, insertone)
	w.rows = w.rows[:0]
	w.stmtsize = 0
}

func (w *sqlWriter) Flush(outdir, database, table string, fileNo int) error {
	// Write the rows that are not part of an INSERT statement yet, so they
	// are not lost when the table ends right after this flush.
	if len(w.rows) > 0 {
		w.appendInsert()
	}

	query := strings.Join(w.inserts, ";\n") + ";\n"
	file, err := dumpOutputPath(outdir, database, table, fmt.Sprintf(".%05d.sql", fileNo))
	if err != nil {
		return err
	}
	err = writeFile(file, query)
	if err != nil {
		return err
	}

	w.inserts = w.inserts[:0]
	w.chunkbytes = 0
	return nil
}

func (w *sqlWriter) Close(outdir, database, table string, fileNo int) error {
	if w.chunkbytes > 0 {
		return w.Flush(outdir, database, table, fileNo)
	}
	return nil
}
