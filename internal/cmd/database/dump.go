package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/dumper"
	"github.com/planetscale/cli/internal/passwordutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/planetscale/cli/internal/proxyutil"

	_ "github.com/go-sql-driver/mysql"

	"github.com/spf13/cobra"

	"vitess.io/vitess/go/mysql"
)

type dumpFlags struct {
	localAddr      string
	remoteAddr     string
	keyspace       string
	shard          string
	replica        bool
	rdonly         bool
	readOnlyRegion string
	tables         string
	wheres         string
	columns        []string
	output         string
	threads        int
	schemaOnly     bool
	outputFormat   string
}

// DumpCmd encapsulates the commands for dumping a database
func DumpCmd(ch *cmdutil.Helper) *cobra.Command {
	f := &dumpFlags{}
	cmd := &cobra.Command{
		Use:   "dump <database> <branch> [options]",
		Short: "Backup and dump your database (Vitess databases only)",
		Long:  "Backup and dump your database.\n\nThis command is only supported for Vitess databases. For Postgres databases, use standard PostgreSQL tools like pg_dump. See: https://planetscale.com/docs/postgres/imports/postgres-migrate-dumprestore",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE:  func(cmd *cobra.Command, args []string) error { return dump(ch, cmd, f, args) },
	}

	cmd.PersistentFlags().StringVar(&f.keyspace, "keyspace",
		"", "Optionally target a specific keyspace to be dumped. Useful for sharded databases.")
	cmd.PersistentFlags().StringVar(&f.shard, "shard", "", "Optional shard to target, must be used with keyspace")
	cmd.PersistentFlags().StringVar(&f.localAddr, "local-addr",
		"", "Local address to bind and listen for connections. By default the proxy binds to 127.0.0.1 with a random port.")
	cmd.PersistentFlags().StringVar(&f.remoteAddr, "remote-addr", "",
		"PlanetScale Database remote network address. By default the remote address is populated automatically from the PlanetScale API. (format: `hostname:port`)")
	cmd.PersistentFlags().BoolVar(&f.replica, "replica", false, "Dump from a replica tablet in the primary region (if available; will fail if not).")
	cmd.PersistentFlags().BoolVar(&f.rdonly, "rdonly", false, "Dump from a rdonly tablet in the primary region (if available; will fail if not). Not for separate read-only regions — use --read-only-region instead.")
	cmd.PersistentFlags().StringVar(&f.readOnlyRegion, "read-only-region", "",
		"Dump from a Vitess read-only region (region slug, display name, or id). List regions with: pscale database read-only-regions list <database>.")
	cmd.PersistentFlags().StringVar(&f.tables, "tables", "",
		"Comma separated string of tables to dump. By default all tables are dumped.")
	cmd.PersistentFlags().StringVar(&f.wheres, "wheres", "",
		"Comma separated string of WHERE clauses to filter the tables to dump. Clauses are matched to --tables in order; commas inside parentheses or quotes do not separate clauses. Only used when you specify tables to dump. Default is not to filter dumped tables.")
	cmd.PersistentFlags().StringVar(&f.output, "output", "",
		"Output directory of the dump. By default the dump is saved to a folder in the current directory.")
	cmd.PersistentFlags().IntVar(&f.threads, "threads", 16, "Number of concurrent threads to use to dump the database.")
	cmd.PersistentFlags().BoolVar(&f.schemaOnly, "schema-only", false, "Only dump schema, skip table data.")
	cmd.PersistentFlags().StringVar(&f.outputFormat, "output-format", "sql",
		"Output format for data: sql (for MySQL, default), json, or csv.")
	cmd.PersistentFlags().StringArrayVar(&f.columns, "columns", nil,
		"Columns to include for specific tables (format: 'table:col1,col2'). Can be specified multiple times for different tables.")

	return cmd
}

func dump(ch *cmdutil.Helper, cmd *cobra.Command, flags *dumpFlags, args []string) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	database := args[0]
	branch := args[1]
	keyspace := flags.keyspace

	if keyspace == "" {
		keyspace = database
	}

	if flags.shard != "" && flags.keyspace == "" {
		return fmt.Errorf("to target a single shard, please pass the --keyspace flag")
	}

	if flags.readOnlyRegion != "" && (flags.rdonly || flags.replica) {
		return fmt.Errorf("--read-only-region cannot be combined with --rdonly or --replica")
	}

	validFormats := map[string]bool{"sql": true, "json": true, "csv": true}
	if !validFormats[flags.outputFormat] {
		return fmt.Errorf("invalid output format: %s. Valid options are: sql, json, csv", flags.outputFormat)
	}

	var wheres map[string]string
	if flags.tables != "" && flags.wheres != "" {
		var err error
		wheres, err = parseWheres(flags.tables, flags.wheres)
		if err != nil {
			return fmt.Errorf("invalid --wheres: %w", err)
		}
	}

	client, err := ch.Client()
	if err != nil {
		return err
	}

	db, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{
		Organization: ch.Config.Organization,
		Database:     database,
	})
	if err != nil {
		switch cmdutil.ErrCode(err) {
		case ps.ErrNotFound:
			return fmt.Errorf("database %s does not exist in organization: %s",
				printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization))
		default:
			return cmdutil.HandleError(err)
		}
	}

	if db.State == ps.DatabaseSleeping {
		return fmt.Errorf("database %s is sleeping, please wake the database and retry this command", printer.BoldBlue(database))
	}

	if db.State == ps.DatabaseAwakening {
		return fmt.Errorf("database %s is waking from sleep, please wait until it's ready and retry this command", printer.BoldBlue(database))
	}

	dbBranch, err := client.DatabaseBranches.Get(ctx, &ps.GetDatabaseBranchRequest{
		Organization: ch.Config.Organization,
		Database:     database,
		Branch:       branch,
	})
	if err != nil {
		switch cmdutil.ErrCode(err) {
		case ps.ErrNotFound:
			return fmt.Errorf("branch %s does not exist in database %s (organization: %s)",
				printer.BoldBlue(branch), printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization))
		default:
			return cmdutil.HandleError(err)
		}
	}

	if !dbBranch.Ready {
		return errors.New("database branch is not ready yet, please try again in a few minutes")
	}

	role := cmdutil.AdministratorRole
	var readOnlyRegionID string
	if flags.readOnlyRegion != "" {
		regions, err := client.ReadOnlyRegions.List(ctx, &ps.ListReadOnlyRegionsRequest{
			Organization: ch.Config.Organization,
			Database:     database,
		})
		if err != nil {
			return cmdutil.HandleError(err)
		}

		ror, err := ps.FindReadOnlyRegion(regions, flags.readOnlyRegion)
		if err != nil {
			return err
		}
		if !ror.Ready {
			return fmt.Errorf("read-only region %s is not ready yet", printer.BoldBlue(flags.readOnlyRegion))
		}

		readOnlyRegionID = ror.ID
		role = cmdutil.ReaderRole
	}

	pw, err := passwordutil.New(ctx, client, passwordutil.Options{
		Organization:     ch.Config.Organization,
		Database:         database,
		Branch:           branch,
		Role:             role,
		Name:             passwordutil.GenerateName("pscale-cli-dump"),
		TTL:              5 * time.Minute,
		ReadOnlyRegionID: readOnlyRegionID,
	})
	if err != nil {
		return cmdutil.HandleError(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := pw.Cleanup(ctx); err != nil {
			ch.Printer.Println("failed to delete credentials: ", err)
		}
	}()

	localAddr := "127.0.0.1:0"
	if flags.localAddr != "" {
		localAddr = flags.localAddr
	}

	remoteAddr := flags.remoteAddr
	if remoteAddr == "" {
		remoteAddr = pw.Password.Hostname
	}

	proxy := proxyutil.New(proxyutil.Config{
		Logger:       cmdutil.NewZapLogger(ch.Debug()),
		UpstreamAddr: remoteAddr,
		Username:     pw.Password.Username,
		Password:     pw.Password.PlainText,
	})
	defer proxy.Close()

	l, err := net.Listen("tcp", localAddr)
	if err != nil {
		return cmdutil.HandleError(err)
	}
	defer l.Close()

	go func() {
		// Use mysql_native_password on the local plaintext loopback proxy so
		// clients do not need TLS or RSA key exchange for caching_sha2_password.
		if err := proxy.Serve(l, mysql.MysqlNativePassword); err != nil {
			ch.Printer.Println("proxy error: ", err)
		}
	}()

	go func() {
		if err := pw.Renew(ctx); err != nil {
			ch.Printer.Println("proxy error: ", err)
		}
	}()

	addr := l.Addr()

	dbName, err := getDatabaseName(keyspace, addr.String())
	if err != nil {
		return err
	}

	dir, err := os.Getwd()
	if err != nil {
		return err
	}

	timestamp := time.Now().Format("20060102_150405")
	if dbName == database {
		dir = filepath.Join(dir, fmt.Sprintf("pscale_dump_%s_%s_%s", database, branch, timestamp))
	} else {
		dir = filepath.Join(dir, fmt.Sprintf("pscale_dump_%s_%s_%s_%s", database, branch, dbName, timestamp))
	}

	if flags.output != "" {
		dir = flags.output
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("backup directory already exists: %s", dir)
		}
		return err
	}

	cfg := dumper.NewDefaultConfig()
	cfg.Threads = flags.threads
	// NOTE(mattrobenolt): credentials are needed even though they aren't used,
	// otherwise, dumper will complain.
	cfg.User = "nobody"
	cfg.Password = "nobody"
	cfg.Address = addr.String()
	cfg.Database = dbName
	cfg.Shard = flags.shard
	cfg.Debug = ch.Debug()
	cfg.StmtSize = 1000000
	cfg.IntervalMs = 10 * 1000
	cfg.ChunksizeInMB = 128
	cfg.SessionVars = []string{"set workload=olap;"}
	cfg.Outdir = dir
	cfg.SchemaOnly = flags.schemaOnly
	cfg.OutputFormat = flags.outputFormat

	if flags.shard != "" {
		useCmd := shardUseCommand(dbName, flags.shard, flags.replica, flags.rdonly)
		cfg.SessionVars = append([]string{useCmd}, cfg.SessionVars...)
	}

	if flags.replica && flags.shard == "" {
		useCmd := "USE @replica;"
		cfg.SessionVars = append([]string{useCmd}, cfg.SessionVars...)
	}

	if flags.rdonly && flags.shard == "" {
		useCmd := "USE @rdonly;"
		cfg.SessionVars = append([]string{useCmd}, cfg.SessionVars...)
	}

	if flags.tables != "" {
		cfg.Table = flags.tables
		cfg.Wheres = wheres
	}

	if len(flags.columns) > 0 {
		includes, err := parseColumnIncludes(flags.columns)
		if err != nil {
			return fmt.Errorf("invalid --columns: %w", err)
		}
		cfg.ColumnIncludes = includes
	}

	d, err := dumper.NewDumper(cfg)
	if err != nil {
		return err
	}

	if flags.tables == "" {
		ch.Printer.Printf("Starting to dump all tables from database %s to folder %s\n",
			printer.BoldBlue(database), printer.Bold(dir))
	} else {
		ch.Printer.Printf("Starting to dump tables '%s' from database %s to folder %s\n",
			printer.BoldRed(flags.tables), printer.BoldBlue(database), printer.BoldBlue(dir))
	}

	end := ch.Printer.PrintProgress("Dumping tables ...")
	defer end()

	start := time.Now()
	err = d.Run(ctx)
	if err != nil {
		return fmt.Errorf("failed to dump database: %s", err)
	}

	end()
	ch.Printer.Printf("Dumping is finished! (elapsed time: %s)\n", time.Since(start))
	return nil
}

func getDatabaseName(name, addr string) (string, error) {
	dsn := fmt.Sprintf("tcp(%s)/", addr)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()

	rows, err := db.Query("SHOW DATABASES")
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var dbs []string
	for rows.Next() {
		var db string
		if err := rows.Scan(&db); err != nil {
			return "", err
		}

		if name == db {
			return db, nil
		}

		dbs = append(dbs, db)
	}

	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("failed getting database names: %s", err)
	}

	return "", fmt.Errorf("could not find a valid database name for this database: %v", dbs)
}

// parseWheres pairs the comma separated --wheres clauses with the tables in
// --tables, in order.
func parseWheres(tables, wheres string) (map[string]string, error) {
	names := strings.Split(tables, ",")
	clauses, err := splitClauses(wheres)
	if err != nil {
		return nil, err
	}
	if len(clauses) > len(names) {
		return nil, fmt.Errorf("got %d WHERE clauses for %d tables", len(clauses), len(names))
	}

	result := make(map[string]string, len(clauses))
	for i, clause := range clauses {
		if strings.TrimSpace(clause) == "" {
			return nil, fmt.Errorf("WHERE clause %d is empty", i+1)
		}
		result[names[i]] = clause
	}
	return result, nil
}

// splitClauses splits SQL WHERE clauses on commas, ignoring commas inside
// parentheses, quotes, and SQL comments, such as the ones in "id IN (1,2)".
// Unbalanced input is an error because the clause boundaries would be ambiguous.
//
// MySQL runs the body of /*! ... */ as SQL, so it is scanned like the rest of
// the clause, but a comma in it never splits: that would cut the comment in two.
func splitClauses(s string) ([]string, error) {
	var clauses []string
	var quote byte
	inExecutable := false
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote != '`' {
				i++
			} else if c == quote {
				quote = 0
			}
		case strings.HasPrefix(s[i:], "/*!"):
			inExecutable = true
			i += 2
		case inExecutable && strings.HasPrefix(s[i:], "*/"):
			inExecutable = false
			i++
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unclosed block comment")
			}
			i += 2 + end + 1
		case c == '-' && i+1 < len(s) && s[i+1] == '-' && (i+2 == len(s) || s[i+2] == ' ' || s[i+2] == '\t' || s[i+2] == '\n' || s[i+2] == '\r'):
			if nl := strings.IndexByte(s[i+2:], '\n'); nl >= 0 {
				i += 2 + nl
			} else {
				i = len(s)
			}
		case c == '#':
			if nl := strings.IndexByte(s[i+1:], '\n'); nl >= 0 {
				i += 1 + nl
			} else {
				i = len(s)
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				return nil, fmt.Errorf("unexpected closing parenthesis at position %d", i+1)
			}
			depth--
		case c == ',' && depth == 0 && !inExecutable:
			clauses = append(clauses, s[start:i])
			start = i + 1
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote", quote)
	}
	if inExecutable {
		return nil, fmt.Errorf("unclosed executable comment")
	}
	if depth > 0 {
		return nil, fmt.Errorf("unclosed parenthesis")
	}
	return append(clauses, s[start:]), nil
}

// parseColumnIncludes parses --columns flags into a map of table name -> column names to include.
func parseColumnIncludes(columns []string) (map[string]map[string]bool, error) {
	result := make(map[string]map[string]bool)

	for _, colSpec := range columns {
		table, colList, found := strings.Cut(colSpec, ":")
		if !found {
			return nil, fmt.Errorf("invalid column spec %q: expected 'table:col1,col2' format", colSpec)
		}
		table = strings.TrimSpace(table)
		if table == "" {
			return nil, fmt.Errorf("invalid column spec %q: table name cannot be empty", colSpec)
		}

		if result[table] == nil {
			result[table] = make(map[string]bool)
		}

		cols := strings.Split(colList, ",")
		for _, col := range cols {
			col = strings.TrimSpace(col)
			if col == "" {
				continue
			}
			result[table][col] = true
		}

		if len(result[table]) == 0 {
			return nil, fmt.Errorf("invalid column spec %q: at least one column must be specified", colSpec)
		}
	}

	return result, nil
}

func shardUseCommand(dbName string, shard string, replica bool, rdonly bool) string {
	target := fmt.Sprintf("%s/%s", dbName, shard)
	if replica {
		target += "@replica"
	} else if rdonly {
		target += "@rdonly"
	}
	return fmt.Sprintf("USE %s;", quoteIdentifier(target))
}

func quoteIdentifier(identifier string) string {
	return "`" + strings.ReplaceAll(identifier, "`", "``") + "`"
}
