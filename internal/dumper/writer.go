package dumper

import "database/sql"

type TableWriter interface {
	Initialize(fieldNames []string, columnTypes []string) error
	// WriteRow formats a single row. Slices in row are reused across calls and
	// must not be retained after WriteRow returns.
	WriteRow(row []sql.RawBytes) (bytesAdded int, err error)
	ShouldFlush() bool
	Flush(outdir, database, table string, fileNo int) error
	Close(outdir, database, table string, fileNo int) error
}
