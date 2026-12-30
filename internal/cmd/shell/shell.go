package shell

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/adrg/xdg"
	"github.com/mitchellh/go-homedir"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
	exec "golang.org/x/sys/execabs"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/passwordutil"
	"github.com/planetscale/cli/internal/printer"
	"github.com/planetscale/cli/internal/promptutil"
	"github.com/planetscale/cli/internal/proxyutil"
	"github.com/planetscale/cli/internal/roleutil"
	"vitess.io/vitess/go/mysql"
)

type shellFlags struct {
	localAddr  string
	remoteAddr string
	dbName     string
	role       string
	replica    bool
	router     string
}

func ShellCmd(ch *cmdutil.Helper, sigc chan os.Signal, signals ...os.Signal) *cobra.Command {
	var flags shellFlags

	cmd := &cobra.Command{
		Use: "shell [database] [branch] [db-name]",
		// we only require database, because we deduct branch automatically
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cmdutil.RequiredArgs("database")(cmd, args); err != nil {
				return err
			}
			if len(args) > 3 {
				return fmt.Errorf("too many arguments\n\n%s", cmd.UsageString())
			}
			return nil
		},
		Short: "Open a shell instance to a database and branch",
		Example: `The shell subcommand opens a secure shell instance to your database.

For MySQL databases, it uses the MySQL command-line client ("mysql").
For Postgres databases, it uses the Postgres command-line client ("psql").

By default, if no branch names are given and there is only one branch, it
automatically opens a shell to that branch:

  pscale shell mydatabase

If there are multiple branches for the given database, you'll be prompted to
choose one. To open a shell instance to a specific branch, pass the branch as a
second argument:

  pscale shell mydatabase mybranch

For Postgres databases, you can optionally specify the logical database
to connect to using --db-name (or as a third argument):

  pscale shell production main --db-name my_db
  pscale shell production main my_db`,
		PersistentPreRunE: cmdutil.CheckAuthentication(ch.Config),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()

			database := args[0]

			runForeground := true
			if !printer.IsTTY || ch.Printer.Format() != printer.Human {
				if _, exists := os.LookupEnv("PSCALE_ALLOW_NONINTERACTIVE_SHELL"); !exists {
					return errors.New("pscale shell only works in interactive mode unless PSCALE_ALLOW_NONINTERACTIVE_SHELL is set")
				}
				runForeground = false
			}

			client, err := ch.Client()
			if err != nil {
				return err
			}

			// Get database info to determine the database kind
			dbInfo, err := client.Databases.Get(ctx, &ps.GetDatabaseRequest{
				Organization: ch.Config.Organization,
				Database:     database,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s does not exist in organization %s",
						printer.BoldBlue(database), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
			}

			// Check database kind and get appropriate client path
			var clientPath string
			var authMethod mysql.AuthMethodDescription
			var isPostgreSQL bool

			switch dbInfo.Kind {
			case "mysql":
				clientPath, authMethod, err = cmdutil.MySQLClientPath()
				if err != nil {
					return err
				}
			case "postgresql", "horizon", "neki":
				clientPath, err = cmdutil.PostgreSQLClientPath()
				if err != nil {
					return err
				}
				isPostgreSQL = true
			default:
				return fmt.Errorf("unsupported database kind: %s. Only 'mysql', 'postgresql', and 'neki' are supported", dbInfo.Kind)
			}

			var branch string
			var dbNamePositional string
			if len(args) >= 2 {
				branch = args[1]
			}
			if len(args) == 3 {
				dbNamePositional = args[2]
			}

			if branch == "" {
				branch, err = promptutil.GetBranch(ctx, client, ch.Config.Organization, database)
				if err != nil {
					return err
				}
			}

			role, err := cmdutil.ResolveAccessRole(flags.role, flags.replica, cmdutil.AdministratorRole)
			if err != nil {
				return err
			}

			// check whether database and branch exist
			_, err = client.DatabaseBranches.Get(ctx, &ps.GetDatabaseBranchRequest{
				Organization: ch.Config.Organization,
				Database:     database,
				Branch:       branch,
			})
			if err != nil {
				switch cmdutil.ErrCode(err) {
				case ps.ErrNotFound:
					return fmt.Errorf("database %s and branch %s does not exist in organization %s",
						printer.BoldBlue(database), printer.BoldBlue(branch), printer.BoldBlue(ch.Config.Organization))
				default:
					return cmdutil.HandleError(err)
				}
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
				return errors.New("database branch is not ready yet")
			}

			if isPostgreSQL {
				if flags.dbName != "" && dbNamePositional != "" {
					return errors.New("only one of --db-name or the positional db-name argument is supported")
				}

				dbName := flags.dbName
				if dbName == "" {
					dbName = dbNamePositional
				}

				return startShellForPostgres(ctx, ch, client, database, branch, dbBranch, dbInfo.Kind, clientPath, role, flags, dbName, sigc, signals, runForeground)
			}

			if flags.dbName != "" || dbNamePositional != "" {
				return errors.New("--db-name / db-name positional argument is only supported for Postgres databases")
			}

			return startShellForMySQL(ctx, ch, client, database, branch, dbBranch, clientPath, authMethod, role, flags, sigc, signals, runForeground)
		},
	}

	cmd.PersistentFlags().StringVar(&ch.Config.Organization, "org", ch.Config.Organization, "The organization for the current user")
	cmd.PersistentFlags().StringVar(&flags.localAddr, "local-addr",
		"", "Local address to bind and listen for connections. By default the proxy binds to 127.0.0.1 with a random port.")
	cmd.PersistentFlags().StringVar(&flags.remoteAddr, "remote-addr", "",
		"PlanetScale Database remote network address. By default the remote address is populated automatically from the PlanetScale API. (format: `hostname:port`)")
	cmd.PersistentFlags().StringVar(&flags.role, "role",
		"", "Role defines the access level, allowed values are: reader, writer, readwriter, admin. Defaults to 'reader' for replica passwords, otherwise defaults to 'admin'.")
	cmd.Flags().BoolVar(&flags.replica, "replica", false, "When enabled, the password will route all reads to the branch's primary replicas and all read-only regions.")
	cmd.Flags().StringVar(&flags.router, "router", "", "Connect through the named router group. Only supported for Neki databases.")
	cmd.Flags().StringVar(&flags.dbName, "db-name", "",
		"Postgres logical database name to connect to (default: postgres). Only supported for Postgres databases.")

	cmd.MarkPersistentFlagRequired("org") // nolint:errcheck

	return cmd
}

type mysqlClient struct {
	mysqlPath    string
	dir          string
	styledBranch string
	historyFile  string
	debug        bool
	printer      *printer.Printer
}

type postgresql struct {
	psqlPath     string
	dir          string
	styledBranch string
	historyFile  string
	debug        bool
	printer      *printer.Printer
	password     string
	pgOptions    string
}

// Run runs the `mysql` client with the given arguments.
func (m *mysqlClient) Run(ctx context.Context, sigc chan os.Signal, signals []os.Signal, runForeground bool, args ...string) error {
	c := exec.CommandContext(ctx, m.mysqlPath, args...)
	if m.dir != "" {
		c.Dir = m.dir
	}

	c.Env = append(os.Environ(),
		fmt.Sprintf("MYSQL_HISTFILE=%s", m.historyFile),
	)

	c.Env = append(c.Env, fmt.Sprintf("MYSQL_PS1=%s", m.styledBranch))

	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin

	if runForeground {
		c.SysProcAttr = sysProcAttr()
		cancel := setupSignals(ctx, c, sigc, signals)
		if cancel != nil {
			defer cancel()
		}
	}

	return c.Run()
}

// Run runs the `psql` client with the given arguments.
func (p *postgresql) Run(ctx context.Context, sigc chan os.Signal, signals []os.Signal, runForeground bool, args ...string) error {
	c := exec.CommandContext(ctx, p.psqlPath, args...)
	if p.dir != "" {
		c.Dir = p.dir
	}

	c.Env = append(os.Environ(),
		fmt.Sprintf("PSQL_HISTORY=%s", p.historyFile),
		fmt.Sprintf("PGPASSWORD=%s", p.password),
	)
	if p.pgOptions != "" {
		c.Env = append(c.Env, fmt.Sprintf("PGOPTIONS=%s", p.pgOptions))
	}

	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin

	if runForeground {
		c.SysProcAttr = sysProcAttr()
		cancel := setupSignals(ctx, c, sigc, signals)
		if cancel != nil {
			defer cancel()
		}
	}

	return c.Run()
}

// shellUsername applies routing suffixes to the role username. Neki branches
// select router groups with a |<name> suffix; replica reads on Neki use
// PGOPTIONS (see shellPgOptions) instead of the |replica suffix.
func shellUsername(username string, replica bool, router string, kind ps.DatabaseEngine) (string, error) {
	if router != "" && kind != ps.DatabaseEngineNeki {
		return "", errors.New("--router is only supported for Neki databases")
	}
	if replica && kind != ps.DatabaseEngineNeki {
		username += "|replica"
	}
	if router != "" {
		username += "|" + router
	}
	return username, nil
}

// nekiReplicaOptions routes a Neki connection to replicas via the psql
// PGOPTIONS environment variable.
const nekiReplicaOptions = "-c __neki.target=REPLICA"

func shellPgOptions(replica bool, kind ps.DatabaseEngine) string {
	if replica && kind == ps.DatabaseEngineNeki {
		return nekiReplicaOptions
	}
	return ""
}

func formatBranch(database string, branch *ps.DatabaseBranch) string {
	branchStr := branch.Name

	if branch.Production {
		branchStr = fmt.Sprintf("|%s %s %s|", warnSign, branch.Name, warnSign)
	}

	return fmt.Sprintf("%s/%s> ", database, branchStr)
}

// Originally we wrote history to the home directory, if present, keep using it
func legacyHistoryFilePath(org, db, branch string) string {
	dir, err := homedir.Dir()
	if err != nil {
		return ""
	}

	historyDir := filepath.Join(dir, ".pscale", "history")

	_, err = os.Stat(historyDir)
	if os.IsNotExist(err) {
		return ""
	}

	historyFilename := fmt.Sprintf("%s.%s.%s", org, db, branch)
	historyFile := filepath.Join(historyDir, historyFilename)

	return historyFile
}

func historyFilePath(org, db, branch string) string {
	legacyHistoryFile := legacyHistoryFilePath(org, db, branch)
	if legacyHistoryFile != "" {
		return legacyHistoryFile
	}

	historyFilePath := fmt.Sprintf(".pscale/history/%s.%s.%s", org, db, branch)

	historyFile, err := xdg.DataFile(historyFilePath)
	if err != nil {
		return ""
	}

	return historyFile
}

func startShellForPostgres(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, database, branch string, dbBranch *ps.DatabaseBranch, kind ps.DatabaseEngine, clientPath string, role cmdutil.PasswordRole, flags shellFlags, dbName string, sigc chan os.Signal, signals []os.Signal, runForeground bool) error {
	// Postgres connects directly, no local proxy needed
	if flags.localAddr != "" {
		return errors.New("--local-addr flag is not supported for Postgres databases")
	}

	// Map role flags to Postgres role inheritance
	inheritedRoles, successor := cmdutil.PostgresInheritedRoles(role)

	// Create a temporary role for Postgres
	pgRole, err := roleutil.New(ctx, client, roleutil.Options{
		Organization:   ch.Config.Organization,
		Database:       database,
		Branch:         branch,
		Name:           passwordutil.GenerateName("pscale-cli-shell"),
		TTL:            5 * time.Minute,
		InheritedRoles: inheritedRoles,
	})
	if err != nil {
		return cmdutil.HandleError(err)
	}

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := pgRole.Cleanup(ctx, successor); err != nil {
			ch.Printer.Println("failed to delete role: ", err)
		}
	}()

	if !pgRole.Role.Ready {
		end := ch.Printer.PrintProgress("Waiting for role to become ready...")
		err = pgRole.WaitUntilReady(ctx)
		end()
		if err != nil {
			return cmdutil.HandleError(err)
		}
	}

	username, err := shellUsername(pgRole.Role.Username, flags.replica, flags.router, kind)
	if err != nil {
		return err
	}
	password := pgRole.Role.Password

	remoteAddr := flags.remoteAddr
	if remoteAddr == "" {
		remoteAddr = pgRole.Role.AccessHostURL
	}

	// For PostgreSQL, connect directly to the remote host without proxy
	remoteHost, remotePort, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		// If remoteAddr doesn't have port, treat it as just a hostname and
		// default to port 5432
		remoteHost = remoteAddr
		remotePort = "5432"
	}

	historyFile := historyFilePath(ch.Config.Organization, database, branch)
	styledBranch := formatBranch(database, dbBranch)

	if dbName == "" {
		dbName = "postgres"
	}

	psqlArgs := postgresPsqlArgs(remoteHost, remotePort, username, dbName, styledBranch)

	psql := &postgresql{
		psqlPath:     clientPath,
		historyFile:  historyFile,
		styledBranch: styledBranch,
		debug:        ch.Debug(),
		printer:      ch.Printer,
		password:     password,
		pgOptions:    shellPgOptions(flags.replica, kind),
	}

	err = psql.Run(ctx, sigc, signals, runForeground, psqlArgs...)
	if err != nil {
		return cmdutil.HandleError(err)
	}
	return nil
}

func postgresPsqlArgs(remoteHost, remotePort, username, dbName, styledBranch string) []string {
	if dbName == "" {
		dbName = "postgres"
	}

	return []string{
		"-h", remoteHost,
		"-p", remotePort,
		"-U", username,
		"-d", dbName,
		"-v", fmt.Sprintf("PROMPT1=%s", styledBranch),
	}
}

func startShellForMySQL(ctx context.Context, ch *cmdutil.Helper, client *ps.Client, database, branch string, dbBranch *ps.DatabaseBranch, clientPath string, authMethod mysql.AuthMethodDescription, role cmdutil.PasswordRole, flags shellFlags, sigc chan os.Signal, signals []os.Signal, runForeground bool) error {
	// Create a password for MySQL
	pw, err := passwordutil.New(ctx, client, passwordutil.Options{
		Organization: ch.Config.Organization,
		Database:     database,
		Branch:       branch,
		Role:         role,
		Name:         passwordutil.GenerateName("pscale-cli-shell"),
		TTL:          5 * time.Minute,
		Replica:      flags.replica,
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

	proxyAddr := l.Addr().String()
	host, port, err := net.SplitHostPort(proxyAddr)
	if err != nil {
		return cmdutil.HandleError(err)
	}

	mysqlArgs := []string{
		"-u",
		"root",
		"-c", // allow comments to pass to the server
		"-s",
		"-t", // the -s (silent) flag disables tabular output, re-enable it.
		"-h", host,
		"-P", port,
	}
	if flags.replica {
		mysqlArgs = append([]string{"--no-defaults"}, mysqlArgs...)
	} else {
		mysqlArgs = append(mysqlArgs, "-D", "@primary")
	}

	historyFile := historyFilePath(ch.Config.Organization, database, branch)
	styledBranch := formatBranch(database, dbBranch)

	m := &mysqlClient{
		mysqlPath:    clientPath,
		historyFile:  historyFile,
		styledBranch: styledBranch,
		debug:        ch.Debug(),
		printer:      ch.Printer,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- proxyutil.ConnectionError(proxy.Serve(l, authMethod))
	}()

	go func() {
		errCh <- m.Run(ctx, sigc, signals, runForeground, mysqlArgs...)
	}()

	go func() {
		errCh <- pw.Renew(ctx)
	}()

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		if err == nil {
			return nil
		}
		return cmdutil.HandleError(err)
	}
}
