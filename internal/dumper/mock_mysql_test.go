package dumper

import (
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"testing"

	"vitess.io/vitess/go/mysql"
	"vitess.io/vitess/go/mysql/replication"
	"vitess.io/vitess/go/sqltypes"
	querypb "vitess.io/vitess/go/vt/proto/query"
	"vitess.io/vitess/go/vt/vtenv"
)

type patternEntry struct {
	re     *regexp.Regexp
	result *sqltypes.Result
	err    error
}

type mockMySQLHandler struct {
	mysql.UnimplementedHandler

	mu            sync.Mutex
	queries       map[string]*sqltypes.Result
	patterns      []patternEntry
	patternErrors []patternEntry
	callCounts    map[string]int
	env           *vtenv.Environment
}

func newMockMySQLHandler() *mockMySQLHandler {
	return &mockMySQLHandler{
		queries:    make(map[string]*sqltypes.Result),
		callCounts: make(map[string]int),
		env:        vtenv.NewTestEnv(),
	}
}

func (h *mockMySQLHandler) AddQuery(query string, result *sqltypes.Result) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.queries[strings.ToLower(query)] = result
}

func (h *mockMySQLHandler) AddQueryPattern(pattern string, result *sqltypes.Result) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.patterns = append(h.patterns, patternEntry{
		re:     regexp.MustCompile("(?s)" + strings.ToLower(pattern)),
		result: result,
	})
}

func (h *mockMySQLHandler) AddQueryErrorPattern(pattern string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.patternErrors = append(h.patternErrors, patternEntry{
		re:  regexp.MustCompile("(?s)" + strings.ToLower(pattern)),
		err: err,
	})
}

func (h *mockMySQLHandler) GetQueryCalledNum(query string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.callCounts[strings.ToLower(query)]
}

func (h *mockMySQLHandler) ComQuery(_ *mysql.Conn, query string, callback func(*sqltypes.Result) error) error {
	normalized := strings.ToLower(query)

	h.mu.Lock()
	h.callCounts[normalized]++
	if res, ok := h.queries[normalized]; ok {
		h.mu.Unlock()
		return callback(res)
	}
	for _, p := range h.patternErrors {
		if p.re.MatchString(normalized) {
			h.mu.Unlock()
			return p.err
		}
	}
	for _, p := range h.patterns {
		if p.re.MatchString(normalized) {
			h.mu.Unlock()
			return callback(p.result)
		}
	}
	h.mu.Unlock()

	return fmt.Errorf("mock mysql server: unexpected query: %s", query)
}

func (h *mockMySQLHandler) ComQueryMulti(*mysql.Conn, string, func(sqltypes.QueryResponse, bool, bool) error) error {
	return fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) ComPrepare(*mysql.Conn, string) ([]*querypb.Field, uint16, error) {
	return nil, 0, fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) ComStmtExecute(*mysql.Conn, *mysql.PrepareData, func(*sqltypes.Result) error) error {
	return fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) ComRegisterReplica(*mysql.Conn, string, uint16, string, string) error {
	return fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) ComBinlogDump(*mysql.Conn, string, uint32) error {
	return fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) ComBinlogDumpGTID(*mysql.Conn, string, uint64, replication.GTIDSet) error {
	return fmt.Errorf("not implemented")
}

func (h *mockMySQLHandler) WarningCount(*mysql.Conn) uint16 {
	return 0
}

func (h *mockMySQLHandler) Env() *vtenv.Environment {
	return h.env
}

func startMockMySQLServer(t *testing.T, handler mysql.Handler) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	server, err := mysql.NewListenerWithConfig(mysql.ListenerConfig{
		Listener:   ln,
		AuthServer: mysql.NewAuthServerNone(),
		Handler:    handler,
	})
	if err != nil {
		_ = ln.Close()
		t.Fatalf("failed to start mock mysql server: %v", err)
	}

	go server.Accept()
	t.Cleanup(func() {
		server.Close()
	})

	return ln.Addr().String()
}
