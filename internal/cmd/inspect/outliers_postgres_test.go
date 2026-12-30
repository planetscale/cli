package inspect

import (
	"database/sql"
	"os"
	"testing"

	qt "github.com/frankban/quicktest"
	_ "github.com/lib/pq"
)

func TestPostgresOutliersRanksByExecutionTime(t *testing.T) {
	dsn := os.Getenv("PSCALE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("PSCALE_TEST_POSTGRES_DSN not set")
	}

	c := qt.New(t)
	db, err := sql.Open("postgres", dsn)
	c.Assert(err, qt.IsNil)
	t.Cleanup(func() { _ = db.Close() })

	tx, err := db.Begin()
	c.Assert(err, qt.IsNil)
	t.Cleanup(func() { _ = tx.Rollback() })

	// Use a temporary stand-in for pg_stat_statements so the test needs no extension.
	// With text sorting, the 25 99-hour entries can push the 100-hour entry out.
	_, err = tx.Exec(`
		SET LOCAL intervalstyle = 'postgres';
		CREATE TEMP TABLE pg_stat_statements (
			dbid oid, total_exec_time double precision, calls bigint, query text
		);
		SET LOCAL search_path = pg_temp, pg_catalog;
		INSERT INTO pg_temp.pg_stat_statements
		SELECT oid, 99 * 3600000, 1, '99-hour query ' || n
		FROM pg_database CROSS JOIN generate_series(1, 25) AS n
		WHERE datname = current_database()
		UNION ALL
		SELECT oid, 100 * 3600000, 1, '100-hour query'
		FROM pg_database
		WHERE datname = current_database();
	`)
	c.Assert(err, qt.IsNil)

	var query string
	for _, chk := range checks {
		if chk.Name == "outliers" {
			query = chk.Postgres.SQL
			break
		}
	}
	c.Assert(query, qt.Not(qt.Equals), "")

	var elapsed, percentage, statement string
	var calls int64
	err = tx.QueryRow(query).Scan(&elapsed, &percentage, &calls, &statement)
	c.Assert(err, qt.IsNil)
	c.Check(statement, qt.Equals, "100-hour query")
}
