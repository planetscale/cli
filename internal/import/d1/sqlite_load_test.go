package d1

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildSQLiteFromDump(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "dump.sql")
	sqlitePath := filepath.Join(dir, "load.sqlite")

	var b strings.Builder
	b.WriteString("PRAGMA defer_foreign_keys=TRUE;\n")
	b.WriteString("CREATE TABLE attachments (\n")
	b.WriteString("  id INTEGER PRIMARY KEY,\n")
	b.WriteString("  payload BLOB\n")
	b.WriteString(");\n")
	hex := strings.Repeat("41", 48000) // ~96 KiB blob, similar to wrangler export lines
	fmt.Fprintf(&b, "INSERT INTO attachments (id, payload) VALUES(1,X'%s');\n", hex)
	b.WriteString("INSERT INTO attachments (id, payload) VALUES(2,NULL);\n")

	if err := os.WriteFile(dumpPath, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatalf("BuildSQLiteFromDump: %v", err)
	}

	counts, err := CountSQLiteRows(context.Background(), sqlitePath, []string{"attachments"})
	if err != nil {
		t.Fatal(err)
	}
	if counts["attachments"] != 2 {
		t.Fatalf("expected 2 rows, got %d", counts["attachments"])
	}
}

func TestEnsureSQLiteFromDumpReusesExisting(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "dump.sql")
	sqlitePath := filepath.Join(dir, "load.sqlite")

	content := "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE t (id INTEGER PRIMARY KEY);\nINSERT INTO t VALUES(1);\n"
	if err := os.WriteFile(dumpPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatal(err)
	}
	info1, err := os.Stat(sqlitePath)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(dumpPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// Touch dump to be newer than sqlite — should rebuild.
	dumpInfo, _ := os.Stat(dumpPath)
	if err := os.Chtimes(dumpPath, dumpInfo.ModTime().Add(time.Second), dumpInfo.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	if err := EnsureSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatal(err)
	}
	info2, err := os.Stat(sqlitePath)
	if err != nil {
		t.Fatal(err)
	}
	if !info2.ModTime().After(info1.ModTime()) {
		t.Fatal("expected rebuild when dump is newer than sqlite")
	}

	// Unchanged dump should reuse without rebuild (meta matches dump size + mtime).
	if err := EnsureSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatal(err)
	}
	info3, err := os.Stat(sqlitePath)
	if err != nil {
		t.Fatal(err)
	}
	if info3.ModTime().After(info2.ModTime()) {
		t.Fatal("expected sqlite reuse without rebuild when dump is unchanged")
	}
}

func TestCanReuseSQLiteRejectsDumpSizeMismatch(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "dump.sql")
	sqlitePath := filepath.Join(dir, "load.sqlite")

	content := "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE t (id INTEGER PRIMARY KEY);\nINSERT INTO t VALUES(1);\n"
	if err := os.WriteFile(dumpPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatal(err)
	}
	if !canReuseSQLite(dumpPath, sqlitePath) {
		t.Fatal("expected reuse immediately after build")
	}

	// Same mtime but different size should not reuse (stale sidecar).
	if err := os.WriteFile(dumpPath, []byte(content+"INSERT INTO t VALUES(2);\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dumpInfo, _ := os.Stat(dumpPath)
	sqliteInfo, _ := os.Stat(sqlitePath)
	if err := os.Chtimes(dumpPath, sqliteInfo.ModTime(), sqliteInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	if canReuseSQLite(dumpPath, sqlitePath) {
		t.Fatalf("expected no reuse when dump size changed (dump=%d meta=%d)", dumpInfo.Size(), len(content))
	}
}

func TestLoadSQLiteDumpChunkedMultiLineCreate(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "create.sql")
	sqlitePath := filepath.Join(dir, "create.sqlite")

	var b strings.Builder
	b.WriteString("PRAGMA defer_foreign_keys=TRUE;\n")
	b.WriteString("CREATE TABLE multi (\n")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "  col_%d TEXT,\n", i)
	}
	b.WriteString("  id INTEGER PRIMARY KEY\n")
	b.WriteString(");\n")
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, "INSERT INTO multi (id) VALUES(%d);\n", i)
	}
	if err := os.WriteFile(dumpPath, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	sqlite3, err := FindSQLite3()
	if err != nil {
		t.Fatal(err)
	}
	// Small chunks force splits that would bisect CREATE TABLE without boundary-aware flushing.
	if err := loadSQLiteDumpChunked(context.Background(), sqlite3, dumpPath, sqlitePath, 200); err != nil {
		t.Fatalf("loadSQLiteDumpChunked: %v", err)
	}

	counts, err := CountSQLiteRows(context.Background(), sqlitePath, []string{"multi"})
	if err != nil {
		t.Fatal(err)
	}
	if counts["multi"] != 10 {
		t.Fatalf("expected 10 rows, got %d", counts["multi"])
	}
}

func TestSQLStatementBoundary(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"CREATE TABLE t (id INTEGER);\n", true},
		{"  );\n", true},
		{"  payload BLOB\n", false},
		{"INSERT INTO t VALUES('a;b');\n", true},
		{"INSERT INTO t VALUES('a;b\n", false},
		{"-- comment only\n", false},
		{"PRAGMA defer_foreign_keys=TRUE;\n", true},
		{"ROLLBACK; -- due to errors\n", true},
		{"INSERT INTO t VALUES(1); -- comment\n", true},
		{"INSERT INTO t VALUES('--');\n", true},
	}
	for _, tc := range tests {
		if got := lineEndsSQLStatement([]byte(tc.line)); got != tc.want {
			t.Fatalf("lineEndsSQLStatement(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestDumpTxnControl(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{"BEGIN TRANSACTION;\n", "BEGIN"},
		{"BEGIN;\n", "BEGIN"},
		{"BEGIN DEFERRED TRANSACTION;\n", "BEGIN"},
		{"COMMIT;\n", "COMMIT"},
		{"COMMIT TRANSACTION;\n", "COMMIT"},
		{"ROLLBACK; -- due to errors\n", "ROLLBACK"},
		{"ROLLBACK TRANSACTION;\n", "ROLLBACK"},
		{"ROLLBACK TO SAVEPOINT x;\n", ""},
		{"END;\n", ""},
		{"INSERT INTO t VALUES('BEGIN TRANSACTION;');\n", ""},
		{"INSERT INTO t VALUES('ROLLBACK; -- due to errors');\n", ""},
		{"-- BEGIN TRANSACTION;\n", ""},
		{"CREATE TRIGGER x AFTER INSERT ON t BEGIN INSERT INTO y VALUES(1); END;\n", ""},
	}
	for _, tc := range tests {
		if got := dumpTxnControl([]byte(tc.line)); got != tc.want {
			t.Fatalf("dumpTxnControl(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func sqliteInsertDump(n int) string {
	var b strings.Builder
	b.WriteString("PRAGMA defer_foreign_keys=TRUE;\n")
	b.WriteString("CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT);\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "INSERT INTO t (id, v) VALUES(%d,'row');\n", i)
	}
	return b.String()
}

func TestLoadSQLiteDumpChunked(t *testing.T) {
	requireSQLite3(t)

	body := sqliteInsertDump(200)
	wrapped := "PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\n" + body +
		"INSERT INTO t (id, v) VALUES(200,'BEGIN TRANSACTION;');\n" +
		"INSERT INTO t (id, v) VALUES(201,'COMMIT;');\n" +
		"INSERT INTO t (id, v) VALUES(202,'ROLLBACK; -- due to errors');\n" +
		"COMMIT;\n"

	tests := []struct {
		name     string
		dump     string
		wantErr  string
		wantRows int64
	}{
		{name: "unwrapped", dump: body, wantRows: 200},
		{name: "begin commit wrapped", dump: wrapped, wantRows: 203},
		{
			name:    "rollback one chunk",
			dump:    "BEGIN TRANSACTION;\n" + sqliteInsertDump(2) + "ROLLBACK; -- due to errors\n",
			wantErr: "ROLLBACK",
		},
		{
			name:    "rollback multi chunk",
			dump:    "BEGIN TRANSACTION;\n" + body + "ROLLBACK; -- due to errors\n",
			wantErr: "ROLLBACK",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dumpPath := filepath.Join(dir, "dump.sql")
			sqlitePath := filepath.Join(dir, "load.sqlite")
			if err := os.WriteFile(dumpPath, []byte(tc.dump), 0o600); err != nil {
				t.Fatal(err)
			}
			sqlite3, err := FindSQLite3()
			if err != nil {
				t.Fatal(err)
			}
			// Small chunks force splits that used to roll back BEGIN TRANSACTION.
			err = loadSQLiteDumpChunked(context.Background(), sqlite3, dumpPath, sqlitePath, 256)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %q, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadSQLiteDumpChunked: %v", err)
			}
			counts, err := CountSQLiteRows(context.Background(), sqlitePath, []string{"t"})
			if err != nil {
				t.Fatal(err)
			}
			if counts["t"] != tc.wantRows {
				t.Fatalf("expected %d rows, got %d", tc.wantRows, counts["t"])
			}
		})
	}
}

func TestLoadSQLiteDumpRejectsDotCommands(t *testing.T) {
	requireSQLite3(t)

	marker := filepath.Join(t.TempDir(), "marker")
	cases := []struct {
		name string
		dump string
	}{
		{
			name: "top-level directive",
			dump: fmt.Sprintf("CREATE TABLE t (id INTEGER PRIMARY KEY);\n.output %s\nINSERT INTO t VALUES(1);\n", marker),
		},
		{
			name: "leading whitespace",
			dump: fmt.Sprintf("CREATE TABLE t (id INTEGER PRIMARY KEY);\n   \t.output %s\n", marker),
		},
		{
			name: "mixed case",
			dump: fmt.Sprintf("CREATE TABLE t (id INTEGER PRIMARY KEY);\n.Output %s\n", marker),
		},
		{
			name: "after multiline statement",
			dump: fmt.Sprintf("CREATE TABLE t (\n  id INTEGER PRIMARY KEY,\n  name TEXT\n);\n.read %s\n", marker),
		},
		{
			name: "after block comment",
			dump: "/* header\n   comment */\n.bail off\nCREATE TABLE t (id INTEGER PRIMARY KEY);\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dumpPath := filepath.Join(dir, "dump.sql")
			sqlitePath := filepath.Join(dir, "load.sqlite")
			if err := os.WriteFile(dumpPath, []byte(tc.dump), 0o600); err != nil {
				t.Fatal(err)
			}
			err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath)
			if err == nil {
				t.Fatal("expected error for dump containing dot-command")
			}
			if !strings.Contains(err.Error(), "dot-command") {
				t.Fatalf("error = %q, want dot-command rejection", err)
			}
			if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
				t.Fatalf("unexpected side effect: marker %s exists", marker)
			}
		})
	}
}

func TestLoadSQLiteDumpSafeModeBlocksHostFunctions(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	dumpPath := filepath.Join(dir, "dump.sql")
	sqlitePath := filepath.Join(dir, "load.sqlite")
	dump := fmt.Sprintf("CREATE TABLE t (id INTEGER PRIMARY KEY);\nSELECT writefile('%s', 'x');\n", marker)
	if err := os.WriteFile(dumpPath, []byte(dump), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err == nil {
		t.Fatal("expected sqlite3 safe mode to reject host file function")
	}
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatalf("unexpected side effect: marker %s exists", marker)
	}
}

func TestLoadSQLiteDumpAllowsMultilineDotText(t *testing.T) {
	requireSQLite3(t)

	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "dump.sql")
	sqlitePath := filepath.Join(dir, "load.sqlite")
	dump := "CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT);\n" +
		"INSERT INTO notes (id, body) VALUES (1, 'first line\n.not_a_directive\nCOMMIT;\nlast line');\n"
	if err := os.WriteFile(dumpPath, []byte(dump), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := BuildSQLiteFromDump(context.Background(), dumpPath, sqlitePath); err != nil {
		t.Fatalf("BuildSQLiteFromDump: %v", err)
	}

	sqlite3, err := FindSQLite3()
	if err != nil {
		t.Fatal(err)
	}
	out, err := runSQLiteQuery(context.Background(), sqlite3, sqlitePath, "SELECT body FROM notes WHERE id = 1;")
	if err != nil {
		t.Fatal(err)
	}
	want := "first line\n.not_a_directive\nCOMMIT;\nlast line"
	if got := strings.TrimRight(string(out), "\r\n"); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}
