package inspect

import (
	"database/sql"
	"os"
	"testing"

	qt "github.com/frankban/quicktest"
	_ "github.com/lib/pq"
)

// TestPostgresLockConflicts exercises the actual diagnostic SQL on PostgreSQL
// with synthetic catalog rows. Set PSCALE_TEST_POSTGRES_DSN to a disposable
// local PostgreSQL instance to run it. All fixture tables are temporary.
func TestPostgresLockConflicts(t *testing.T) {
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

	_, err = tx.Exec(`
		CREATE TEMP TABLE pg_locks (
			pid int, locktype text, database oid, relation oid, page int,
			tuple smallint, virtualxid text, transactionid xid, classid oid,
			objid oid, objsubid smallint, mode text, granted bool,
			waitstart timestamptz
		);
		CREATE TEMP TABLE pg_stat_activity (
			pid int, state text, query_start timestamptz, query text
		);
		CREATE TEMP TABLE pg_class (oid oid, relname text);
		SET LOCAL search_path = pg_temp, pg_catalog;
		INSERT INTO pg_temp.pg_stat_activity VALUES
			(101, 'active', clock_timestamp(), 'reader'),
			(102, 'active', clock_timestamp(), 'writer'),
			(103, 'active', clock_timestamp(), 'waiting'),
			(104, 'active', clock_timestamp(), 'waiting downstream'),
			(105, 'active', clock_timestamp(), 'second reader');
		INSERT INTO pg_temp.pg_class VALUES (1, 'items'), (2, 'other_items');
	`)
	c.Assert(err, qt.IsNil)

	var query string
	for _, chk := range checks {
		if chk.Name == "locks" {
			query = chk.Postgres.SQL
			break
		}
	}
	c.Assert(query, qt.Not(qt.Equals), "")

	type lock struct {
		pid, relation int
		mode          string
		granted       bool
	}
	type blocker struct {
		PID   int
		Mode  string
		Count int
	}
	run := func(t *testing.T, locks []lock, want []blocker) {
		t.Helper()
		c := qt.New(t)
		_, err := tx.Exec("TRUNCATE pg_temp.pg_locks")
		c.Assert(err, qt.IsNil)
		for queuePosition, l := range locks {
			_, err := tx.Exec(`
				INSERT INTO pg_temp.pg_locks (pid, locktype, database, relation, mode, granted, waitstart)
				VALUES ($1, 'relation', 1, $2, $3, $4, CASE WHEN NOT $4 THEN to_timestamp($5) END)
			`, l.pid, l.relation, l.mode, l.granted, queuePosition)
			c.Assert(err, qt.IsNil)
		}
		rows, err := tx.Query(query)
		c.Assert(err, qt.IsNil)
		defer rows.Close()
		var got []blocker
		for rows.Next() {
			var b blocker
			var state, relation, mode, lockType, age, queryText sql.NullString
			err = rows.Scan(&b.PID, &state, &relation, &mode, &lockType, &age, &b.Count, &queryText)
			c.Assert(err, qt.IsNil)
			b.Mode = mode.String
			got = append(got, b)
		}
		c.Assert(rows.Err(), qt.IsNil)
		c.Check(got, qt.DeepEquals, want)
	}

	t.Run("compatible reader not a blocker", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "RowExclusiveLock", true},
			{103, 1, "ShareLock", false},
		}, []blocker{{102, "RowExclusiveLock", 1}})
	})

	t.Run("only conflicting modes reported", func(t *testing.T) {
		run(t, []lock{
			{102, 1, "AccessShareLock", true},
			{102, 1, "RowExclusiveLock", true},
			{103, 1, "ShareLock", false},
		}, []blocker{{102, "RowExclusiveLock", 1}})
	})

	t.Run("transitive blockers", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "RowExclusiveLock", true},
			{103, 1, "ShareLock", false},
			{103, 2, "RowExclusiveLock", true},
			{104, 2, "ShareLock", false},
		}, []blocker{{102, "RowExclusiveLock", 2}})
	})

	t.Run("migration queue", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "AccessExclusiveLock", false},
			{103, 1, "AccessShareLock", false},
			{104, 1, "AccessShareLock", false},
		}, []blocker{{101, "AccessShareLock", 3}})
	})

	t.Run("root is the holder when a queued session blocks another table", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "AccessExclusiveLock", false},
			{103, 2, "RowExclusiveLock", true},
			{103, 1, "AccessShareLock", false},
			{104, 2, "ShareLock", false},
		}, []blocker{{101, "AccessShareLock", 3}})
	})

	t.Run("later request does not block earlier request", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "ShareLock", true},
			{103, 1, "RowExclusiveLock", false},
			{104, 1, "AccessExclusiveLock", false},
		}, []blocker{{102, "ShareLock", 2}, {101, "AccessShareLock", 1}})
	})

	t.Run("lock upgrade bypasses queued request", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "ShareLock", true},
			{103, 1, "AccessShareLock", true},
			{104, 1, "AccessExclusiveLock", false},
			{103, 1, "RowExclusiveLock", false},
		}, []blocker{{102, "ShareLock", 2}, {101, "AccessShareLock", 1}})
	})

	t.Run("upgrade moves ahead of an intervening compatible waiter", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "AccessShareLock", true},
			{102, 1, "RowShareLock", true},
			{105, 1, "AccessShareLock", true},
			{103, 1, "AccessExclusiveLock", false},
			{104, 1, "RowShareLock", false},
			{101, 1, "ExclusiveLock", false},
		}, []blocker{{102, "RowShareLock", 3}, {105, "AccessShareLock", 2}})
	})

	t.Run("a second upgrade moves ahead of an already advanced upgrade", func(t *testing.T) {
		run(t, []lock{
			{101, 1, "RowShareLock", true},
			{102, 1, "ShareRowExclusiveLock", true},
			{104, 1, "AccessShareLock", true},
			{105, 1, "AccessShareLock", true},
			{103, 1, "ExclusiveLock", false},
			{101, 1, "AccessExclusiveLock", false},
			{104, 1, "RowExclusiveLock", false},
		}, []blocker{{102, "ShareRowExclusiveLock", 3}, {105, "AccessShareLock", 2}})
	})

	t.Run("holding a different lock does not move a waiter", func(t *testing.T) {
		run(t, []lock{
			{101, 2, "AccessShareLock", true},
			{102, 1, "ExclusiveLock", true},
			{105, 1, "AccessShareLock", true},
			{103, 2, "AccessExclusiveLock", false},
			{104, 1, "RowShareLock", false},
			{101, 1, "AccessExclusiveLock", false},
		}, []blocker{{102, "ExclusiveLock", 3}, {105, "AccessShareLock", 2}})
	})

	// https://www.postgresql.org/docs/current/explicit-locking.html
	modes := []string{
		"AccessShareLock", "RowShareLock", "RowExclusiveLock",
		"ShareUpdateExclusiveLock", "ShareLock", "ShareRowExclusiveLock",
		"ExclusiveLock", "AccessExclusiveLock",
	}
	conflicts := []string{
		"00000001",
		"00000011",
		"00001111",
		"00011111",
		"00110111",
		"00111111",
		"01111111",
		"11111111",
	}
	for i, waiting := range modes {
		for j, holding := range modes {
			t.Run(waiting+"/"+holding, func(t *testing.T) {
				var want []blocker
				if conflicts[i][j] == '1' {
					want = []blocker{{102, holding, 1}}
				}
				run(t, []lock{{102, 1, holding, true}, {103, 1, waiting, false}}, want)
			})
		}
	}
}
