package d1

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	execabs "golang.org/x/sys/execabs"
)

const defaultSQLiteChunkBytes = 64 << 20 // 64 MiB of SQL per .read batch

type sqliteSourceMeta struct {
	DumpSize    int64     `json:"dump_size"`
	DumpModTime time.Time `json:"dump_mod_time"`
}

// EnsureSQLiteFromDump loads dump SQL into sqlite unless a fresh-enough database already exists.
func EnsureSQLiteFromDump(ctx context.Context, dumpPath, sqlitePath string) error {
	if canReuseSQLite(dumpPath, sqlitePath) {
		return nil
	}
	return buildSQLiteFromDump(ctx, dumpPath, sqlitePath)
}

// BuildSQLiteFromDump always rebuilds sqlite from the dump (tests and forced refresh).
func BuildSQLiteFromDump(ctx context.Context, dumpPath, sqlitePath string) error {
	return buildSQLiteFromDump(ctx, dumpPath, sqlitePath)
}

func buildSQLiteFromDump(ctx context.Context, dumpPath, sqlitePath string) error {
	dumpPath, err := ValidateInputPath(dumpPath)
	if err != nil {
		return err
	}

	sqlite3, err := FindSQLite3()
	if err != nil {
		return err
	}

	if err := os.RemoveAll(sqlitePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(sqliteSourceMetaPath(sqlitePath))

	dir := filepath.Dir(sqlitePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	if err := loadSQLiteDumpChunked(ctx, sqlite3, dumpPath, sqlitePath, defaultSQLiteChunkBytes); err != nil {
		_ = os.RemoveAll(sqlitePath)
		return err
	}
	return writeSQLiteSourceMeta(dumpPath, sqlitePath)
}

func sqliteSourceMetaPath(sqlitePath string) string {
	return sqlitePath + ".source"
}

func writeSQLiteSourceMeta(dumpPath, sqlitePath string) error {
	dumpInfo, err := os.Stat(dumpPath)
	if err != nil {
		return err
	}
	meta := sqliteSourceMeta{
		DumpSize:    dumpInfo.Size(),
		DumpModTime: dumpInfo.ModTime(),
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return os.WriteFile(sqliteSourceMetaPath(sqlitePath), data, 0o600)
}

func canReuseSQLite(dumpPath, sqlitePath string) bool {
	dumpInfo, err := os.Stat(dumpPath)
	if err != nil {
		return false
	}
	sqliteInfo, err := os.Stat(sqlitePath)
	if err != nil || sqliteInfo.Size() == 0 {
		return false
	}
	if !sqliteHasTables(sqlitePath) {
		return false
	}
	metaData, err := os.ReadFile(sqliteSourceMetaPath(sqlitePath))
	if err != nil {
		return false
	}
	var meta sqliteSourceMeta
	if err := json.Unmarshal(metaData, &meta); err != nil {
		return false
	}
	if meta.DumpSize != dumpInfo.Size() {
		return false
	}
	if !meta.DumpModTime.Equal(dumpInfo.ModTime()) {
		return false
	}
	return true
}

func sqliteHasTables(sqlitePath string) bool {
	sqlite3, err := FindSQLite3()
	if err != nil {
		return false
	}
	out, err := execabs.Command(sqlite3, sqliteCLIArgs(sqlitePath, "SELECT 1 FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' LIMIT 1;")...).CombinedOutput()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "1"
}

func loadSQLiteDumpChunked(ctx context.Context, sqlite3, dumpPath, sqlitePath string, chunkBytes int64) error {
	dump, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	defer dump.Close()

	chunkDir, err := os.MkdirTemp("", "pscale-d1-sqlite-chunk-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(chunkDir)

	reader := bufio.NewReader(dump)
	var (
		chunkIdx   int
		chunkFile  *os.File
		chunkPath  string
		chunkSize  int64
		lineNo     int
		totalLines int
		scanner    sqliteDumpScanner
	)
	defer func() {
		if chunkFile != nil {
			_ = chunkFile.Close()
		}
	}()

	flushChunk := func() error {
		if chunkFile == nil {
			return nil
		}
		if _, err := chunkFile.WriteString("\nCOMMIT;\n"); err != nil {
			_ = chunkFile.Close()
			chunkFile = nil
			return err
		}
		if err := chunkFile.Close(); err != nil {
			chunkFile = nil
			return err
		}
		chunkFile = nil

		// Each chunk is a new sqlite3 process fed via stdin so -safe mode can
		// stay enabled (safe mode disallows .read). sqlite3 .dump wraps the
		// whole file in BEGIN TRANSACTION ... COMMIT, so we strip dump-level
		// txn control and wrap each chunk in its own transaction.
		in, err := os.Open(chunkPath)
		if err != nil {
			return err
		}
		defer in.Close()

		cmd := execabs.CommandContext(ctx, sqlite3, sqliteCLIArgs(sqlitePath)...)
		var stderr bytes.Buffer
		cmd.Stdin = in
		cmd.Stdout = io.Discard
		cmd.Stderr = &stderr
		runErr := cmd.Run()
		_ = in.Close()
		if runErr != nil {
			return fmt.Errorf(
				"sqlite3 chunk %d (through line %d): %w: %s",
				chunkIdx,
				lineNo,
				runErr,
				truncateLoadError(stderr.String(), 2048),
			)
		}
		return os.Remove(chunkPath)
	}

	startChunk := func() error {
		chunkIdx++
		chunkPath = filepath.Join(chunkDir, fmt.Sprintf("chunk-%04d.sql", chunkIdx))
		f, err := os.OpenFile(chunkPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		if _, err := f.WriteString("PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\n"); err != nil {
			_ = f.Close()
			return err
		}
		chunkFile = f
		chunkSize = 0
		return nil
	}

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			lineNo++
			totalLines++
			if scanner.atStatementStart() {
				if isSQLiteDotCommand(line) {
					return fmt.Errorf("sqlite dump contains unsupported dot-command (line %d): remove client directives from the dump and retry", lineNo)
				}
				switch dumpTxnControl(line) {
				case "ROLLBACK":
					return fmt.Errorf("sqlite dump contains ROLLBACK (line %d): the export was produced from a database that encountered errors; re-export a consistent dump and retry", lineNo)
				case "BEGIN", "COMMIT":
					continue
				}
			}
			scanner.scanLine(line)
			if chunkFile == nil {
				if err := startChunk(); err != nil {
					return err
				}
			}
			if _, werr := chunkFile.Write(line); werr != nil {
				return werr
			}
			chunkSize += int64(len(line))
			if chunkSize >= chunkBytes && scanner.atStatementStart() && lineEndsSQLStatement(line) {
				if err := flushChunk(); err != nil {
					return err
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}

	if err := flushChunk(); err != nil {
		return fmt.Errorf("sqlite3 load failed: %w", err)
	}
	if totalLines == 0 {
		return fmt.Errorf("sqlite3 load failed: dump is empty")
	}
	return nil
}

type sqliteDumpScanner struct {
	inSingle       bool
	inDouble       bool
	inBacktick     bool
	inBracket      bool
	inBlockComment bool
	inStmt         bool
}

func (s *sqliteDumpScanner) atStatementStart() bool {
	return !s.inSingle && !s.inDouble && !s.inBacktick && !s.inBracket && !s.inBlockComment && !s.inStmt
}

func (s *sqliteDumpScanner) scanLine(line []byte) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case s.inSingle:
			if c == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					i++
					continue
				}
				s.inSingle = false
			}
		case s.inDouble:
			if c == '"' {
				if i+1 < len(line) && line[i+1] == '"' {
					i++
					continue
				}
				s.inDouble = false
			}
		case s.inBacktick:
			if c == '`' {
				if i+1 < len(line) && line[i+1] == '`' {
					i++
					continue
				}
				s.inBacktick = false
			}
		case s.inBracket:
			if c == ']' {
				s.inBracket = false
			}
		case s.inBlockComment:
			if c == '*' && i+1 < len(line) && line[i+1] == '/' {
				s.inBlockComment = false
				i++
			}
		default:
			switch c {
			case ' ', '\t', '\r', '\n':
				continue
			case '-':
				if i+1 < len(line) && line[i+1] == '-' {
					return
				}
				s.inStmt = true
			case '/':
				if i+1 < len(line) && line[i+1] == '*' {
					s.inBlockComment = true
					i++
					continue
				}
				s.inStmt = true
			case '\'':
				s.inSingle = true
				s.inStmt = true
			case '"':
				s.inDouble = true
				s.inStmt = true
			case '`':
				s.inBacktick = true
				s.inStmt = true
			case '[':
				s.inBracket = true
				s.inStmt = true
			case ';':
				s.inStmt = false
			default:
				s.inStmt = true
			}
		}
	}
}

func isSQLiteDotCommand(line []byte) bool {
	s := strings.TrimSpace(strings.TrimPrefix(string(line), "\ufeff"))
	return strings.HasPrefix(s, ".")
}

func truncateLoadError(msg string, max int) string {
	msg = strings.TrimSpace(msg)
	if len(msg) <= max {
		return msg
	}
	return msg[:max] + "..."
}

// lineEndsSQLStatement reports whether line completes a standalone SQL statement.
// Chunk flushes use this so multi-line CREATE TABLE blocks are never split.
func lineEndsSQLStatement(line []byte) bool {
	s := strings.TrimSpace(string(line))
	if s == "" || strings.HasPrefix(s, "--") {
		return false
	}
	return sqlEndsWithSemicolon(s)
}

func sqlEndsWithSemicolon(s string) bool {
	end := sqlSemicolonIndex(s)
	if end < 0 {
		return false
	}
	rest := strings.TrimSpace(s[end+1:])
	return rest == "" || strings.HasPrefix(rest, "--")
}

// dumpTxnControl reports dump-level transaction statements that must not be
// executed across chunked sqlite3 processes. Values are "BEGIN", "COMMIT",
// "ROLLBACK", or "". Quote-aware: INSERT values that merely contain these
// words are ignored. END is not treated as COMMIT so CREATE TRIGGER bodies
// are left intact.
func dumpTxnControl(line []byte) string {
	s := strings.TrimSpace(string(line))
	if s == "" || strings.HasPrefix(s, "--") {
		return ""
	}
	end := sqlSemicolonIndex(s)
	if end < 0 {
		return ""
	}
	rest := strings.TrimSpace(s[end+1:])
	if rest != "" && !strings.HasPrefix(rest, "--") {
		return ""
	}
	return txnControlKind(strings.TrimSpace(s[:end]))
}

func txnControlKind(stmt string) string {
	fields := strings.Fields(strings.ToUpper(stmt))
	if len(fields) == 0 {
		return ""
	}
	switch fields[0] {
	case "BEGIN":
		for _, f := range fields[1:] {
			switch f {
			case "DEFERRED", "IMMEDIATE", "EXCLUSIVE", "TRANSACTION":
			default:
				return ""
			}
		}
		return "BEGIN"
	case "COMMIT":
		if len(fields) == 1 || (len(fields) == 2 && fields[1] == "TRANSACTION") {
			return "COMMIT"
		}
		return ""
	case "ROLLBACK":
		if len(fields) >= 2 && fields[1] == "TO" {
			return ""
		}
		if len(fields) == 1 || (len(fields) == 2 && fields[1] == "TRANSACTION") {
			return "ROLLBACK"
		}
		return ""
	}
	return ""
}

// sqlSemicolonIndex returns the last semicolon outside quotes and comments, or -1.
func sqlSemicolonIndex(s string) int {
	inSingle := false
	end := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			if inSingle && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			inSingle = !inSingle
			continue
		}
		if !inSingle && c == '-' && i+1 < len(s) && s[i+1] == '-' {
			break
		}
		if c == ';' && !inSingle {
			end = i
		}
	}
	return end
}
