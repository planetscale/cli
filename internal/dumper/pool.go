package dumper

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
)

const (
	connectTimeout = 30 * time.Second
	// Allow up to MySQL's maximum packet size (1 GiB) on writes so the server
	// and loader's --max-query-size enforce limits rather than the driver's
	// 64 MiB default.
	maxWritePacketSize = 1 << 30
)

// RowCursor streams rows from a single query result.
type RowCursor interface {
	ColumnTypes() ([]string, error)
	Next() bool
	RowValues() ([]sql.RawBytes, error)
	Err() error
	Close() error
}

type connClient interface {
	Exec(query string) error
	Query(query string) (RowCursor, error)
	Close() error
}

type sqlConnClient struct {
	conn *sql.Conn
}

func (c *sqlConnClient) Exec(query string) error {
	_, err := c.conn.ExecContext(context.Background(), query)
	return err
}

func (c *sqlConnClient) Query(query string) (RowCursor, error) {
	rows, err := c.conn.QueryContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	return &sqlRowCursor{rows: rows}, nil
}

func (c *sqlConnClient) Close() error {
	return c.conn.Close()
}

type sqlRowCursor struct {
	rows *sql.Rows
	raw  []sql.RawBytes
	dest []any
}

func (r *sqlRowCursor) ColumnTypes() ([]string, error) {
	colTypes, err := r.rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(colTypes))
	for i, ct := range colTypes {
		names[i] = ct.DatabaseTypeName()
	}
	return names, nil
}

func (r *sqlRowCursor) Next() bool {
	return r.rows.Next()
}

func (r *sqlRowCursor) RowValues() ([]sql.RawBytes, error) {
	if r.dest == nil {
		cols, err := r.rows.Columns()
		if err != nil {
			return nil, err
		}
		r.raw = make([]sql.RawBytes, len(cols))
		r.dest = make([]any, len(cols))
		for i := range r.raw {
			r.dest[i] = &r.raw[i]
		}
	}
	clear(r.raw)
	if err := r.rows.Scan(r.dest...); err != nil {
		return nil, err
	}
	return r.raw, nil
}

func (r *sqlRowCursor) Err() error {
	return r.rows.Err()
}

func (r *sqlRowCursor) Close() error {
	return r.rows.Close()
}

// Pool tuple.
type Pool struct {
	mu    sync.RWMutex
	log   *zap.Logger
	db    *sql.DB
	conns chan *Connection
}

// Connection tuple.
type Connection struct {
	ID     int
	client connClient
}

// Execute used to executes the query.
func (conn *Connection) Execute(query string) error {
	return conn.client.Exec(query)
}

// Fetch used to fetch the results as strings.
func (conn *Connection) Fetch(query string) (rows [][]string, err error) {
	cursor, err := conn.client.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := cursor.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	for cursor.Next() {
		raw, err := cursor.RowValues()
		if err != nil {
			return nil, err
		}
		row := make([]string, len(raw))
		for i, v := range raw {
			if v != nil {
				row[i] = string(v)
			}
		}
		rows = append(rows, row)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// StreamFetch used to stream query results.
func (conn *Connection) StreamFetch(query string) (RowCursor, error) {
	return conn.client.Query(query)
}

// NewPool creates the new pool.
func NewPool(log *zap.Logger, cap int, address string, user string, password string, vars []string, database string) (*Pool, error) {
	cfg := mysql.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = address
	cfg.DBName = database
	cfg.Collation = "utf8mb4_general_ci"
	cfg.Timeout = connectTimeout
	cfg.MaxAllowedPacket = maxWritePacketSize
	cfg.AllowNativePasswords = true
	cfg.MultiStatements = true

	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(cap)
	db.SetMaxIdleConns(cap)
	db.SetConnMaxLifetime(0)

	conns := make(chan *Connection, cap)
	closeOpened := func() {
		close(conns)
		for conn := range conns {
			_ = conn.client.Close()
		}
		_ = db.Close()
	}

	for i := 0; i < cap; i++ {
		connectCtx, cancel := context.WithTimeout(context.Background(), connectTimeout)
		sqlConn, err := db.Conn(connectCtx)
		cancel()
		if err != nil {
			closeOpened()
			return nil, err
		}
		conn := &Connection{ID: i, client: &sqlConnClient{conn: sqlConn}}
		for _, v := range vars {
			if err := conn.Execute(v); err != nil {
				_ = sqlConn.Close()
				closeOpened()
				return nil, err
			}
		}

		conns <- conn
	}

	return &Pool{
		log:   log,
		db:    db,
		conns: conns,
	}, nil
}

// Get used to get one connection from the pool.
func (p *Pool) Get() *Connection {
	conns := p.getConns()
	if conns == nil {
		return nil
	}
	conn := <-conns
	return conn
}

// Put used to put one connection to the pool.
func (p *Pool) Put(conn *Connection) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.conns == nil {
		if conn != nil && conn.client != nil {
			_ = conn.client.Close()
		}
		return
	}
	p.conns <- conn
}

// Close used to close the pool and the connections.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.conns != nil {
		close(p.conns)
		for conn := range p.conns {
			_ = conn.client.Close()
		}
		p.conns = nil
	}
	if p.db != nil {
		_ = p.db.Close()
		p.db = nil
	}
}

func (p *Pool) getConns() chan *Connection {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conns
}
