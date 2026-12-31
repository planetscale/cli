package dumper

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
	vmysql "vitess.io/vitess/go/mysql"
	"vitess.io/vitess/go/sqltypes"
	querypb "vitess.io/vitess/go/vt/proto/query"
)

type pipeListener struct {
	connections chan net.Conn
	closed      chan struct{}
}

type pipeAddress string

func (a pipeAddress) Network() string { return "pipe" }
func (a pipeAddress) String() string  { return string(a) }

func (l *pipeListener) Addr() net.Addr { return pipeAddress("restore-fixture") }
func (l *pipeListener) Close() error   { close(l.closed); return nil }
func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connections:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func TestRestoreRejectsInterruptedDumpBeforeConnecting(t *testing.T) {
	source := newMockMySQLHandler()
	target := newMockMySQLHandler()
	for _, h := range []*mockMySQLHandler{source, target} {
		h.AddQueryPattern("^use ", &sqltypes.Result{})
		h.AddQueryPattern("^set ", &sqltypes.Result{})
	}
	for _, table := range []string{"accounts", "orders"} {
		schema := "CREATE TABLE " + table + " (id INT PRIMARY KEY)"
		source.AddQuery("SHOW CREATE TABLE `test`.`"+table+"`", &sqltypes.Result{
			Fields: []*querypb.Field{{Name: "Table", Type: querypb.Type_VARCHAR}, {Name: "Create Table", Type: querypb.Type_VARCHAR}},
			Rows:   [][]sqltypes.Value{{sqltypes.NewVarChar(table), sqltypes.NewVarChar(schema)}},
		})
		fields := &sqltypes.Result{Rows: [][]sqltypes.Value{testRow("id", "")}}
		for _, name := range []string{"Field", "Type", "Null", "Key", "Default", "Extra"} {
			fields.Fields = append(fields.Fields, &querypb.Field{Name: name, Type: querypb.Type_VARCHAR})
		}
		source.AddQuery("SHOW FIELDS FROM `"+table+"`", fields)
		target.AddQuery(schema, &sqltypes.Result{})
		target.AddQuery("DROP TABLE IF EXISTS `test`.`"+table+"`", &sqltypes.Result{})
	}
	source.AddQueryPattern("^select .*from `test`\\.`accounts`", &sqltypes.Result{
		Fields: []*querypb.Field{{Name: "id", Type: querypb.Type_INT32}},
		Rows:   [][]sqltypes.Value{{sqltypes.NewInt32(17)}},
	})
	source.AddQueryErrorPattern("^select .*from `test`\\.`orders`", errors.New("source disconnected during export"))
	target.AddQueryPattern("^insert into `accounts`", &sqltypes.Result{})

	targetDialed := false
	listeners := map[string]*pipeListener{}
	for addr, handler := range map[string]*mockMySQLHandler{"source:3306": source, "target:3306": target} {
		l := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
		s, err := vmysql.NewListenerWithConfig(vmysql.ListenerConfig{Listener: l, AuthServer: vmysql.NewAuthServerNone(), Handler: handler})
		if err != nil {
			t.Fatal(err)
		}
		listeners[addr] = l
		go s.Accept()
		t.Cleanup(s.Close)
	}
	driver.RegisterDialContext("tcp", func(ctx context.Context, addr string) (net.Conn, error) {
		if addr == "target:3306" {
			targetDialed = true
		}
		if l := listeners[addr]; l != nil {
			client, server := net.Pipe()
			select {
			case l.connections <- server:
				return client, nil
			case <-ctx.Done():
				client.Close()
				server.Close()
				return nil, ctx.Err()
			}
		}
		return nil, errors.New("unknown mysql fixture address")
	})
	t.Cleanup(func() { driver.DeregisterDialContext("tcp") })

	cfg := NewDefaultConfig()
	cfg.Database = "test"
	cfg.Table = "accounts,orders"
	cfg.Outdir = t.TempDir()
	cfg.Address = "source:3306"
	cfg.Threads = 1
	cfg.IntervalMs = 1000
	cfg.StmtSize = 1000000
	cfg.ChunksizeInMB = 128
	cfg.User = "mock"
	cfg.Password = "mock"
	dump, err := NewDumper(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = dump.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "source disconnected during export") {
		t.Fatalf("dump error = %v", err)
	}
	if _, err = os.Stat(filepath.Join(cfg.Outdir, "test.orders.00001.sql")); !os.IsNotExist(err) {
		t.Fatalf("orders data file stat = %v", err)
	}

	cfg.Address = "target:3306"
	cfg.OverwriteTables = true
	cfg.MaxQuerySize = 16 * 1024 * 1024
	loader, err := NewLoader(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = loader.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "incomplete dump") {
		t.Fatalf("restore error = %v, want incomplete dump error", err)
	}
	if targetDialed {
		t.Fatal("restore connected to the target before rejecting the dump")
	}

	cfg.Outdir = t.TempDir()
	cfg.Address = "source:3306"
	cfg.Table = "accounts"
	if err := dump.Run(context.Background()); err != nil {
		t.Fatalf("complete export: %v", err)
	}

	cfg.Address = "target:3306"
	if err := loader.Run(context.Background()); err != nil {
		t.Fatalf("restore complete export: %v", err)
	}
	if got := target.GetQueryCalledNum("INSERT INTO `accounts`(`id`) VALUES\n(17)"); got != 1 {
		t.Fatalf("accounts insert count = %d, want 1", got)
	}
}

func TestRestoreDumpInventory(t *testing.T) {
	const filename = "test.orders.00001.sql"
	const insert = "INSERT INTO orders VALUES (1);"
	for _, tt := range []struct {
		name     string
		metadata string
		data     string
		wantErr  string
		wantData int
	}{
		{name: "legacy without metadata", data: insert, wantData: 1},
		{name: "legacy with empty metadata", metadata: " ", data: insert, wantData: 1},
		{name: "complete", metadata: `{"version":1,"complete":true,"files":{"test.orders.00001.sql":30}}`, data: insert, wantData: 1},
		{name: "empty table", metadata: `{"version":1,"complete":true,"files":{}}`},
		{name: "unexpected chunk", metadata: `{"version":1,"complete":true,"files":{}}`, data: insert, wantErr: "unexpected file"},
		{name: "missing chunk", metadata: `{"version":1,"complete":true,"files":{"test.orders.00001.sql":30}}`, wantErr: filename},
		{name: "truncated chunk", metadata: `{"version":1,"complete":true,"files":{"test.orders.00001.sql":30}}`, data: "INSERT", wantErr: filename},
		{name: "malformed metadata", metadata: "{", wantErr: "dump metadata"},
		{name: "unknown version", metadata: `{"version":2,"complete":true,"files":{}}`, wantErr: "version 2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.metadata != "" {
				if err := os.WriteFile(filepath.Join(dir, "metadata"), []byte(strings.TrimSpace(tt.metadata)), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tt.data != "" {
				if err := os.WriteFile(filepath.Join(dir, filename), []byte(tt.data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			loader, err := NewLoader(NewDefaultConfig())
			if err != nil {
				t.Fatal(err)
			}
			files, err := loader.loadFiles(dir)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("loadFiles error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := len(files.tables); got != tt.wantData {
				t.Errorf("selected data files = %d, want %d", got, tt.wantData)
			}
		})
	}
}
