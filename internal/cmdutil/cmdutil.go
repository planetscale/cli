package cmdutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/printer"

	ps "github.com/planetscale/cli/internal/planetscale"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	exec "golang.org/x/sys/execabs"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"vitess.io/vitess/go/mysql"
)

const WarnAuthMessage = "not authenticated yet. Please run 'pscale auth login'"

type PasswordRole int

const (
	ReaderRole PasswordRole = iota
	WriterRole
	ReadWriterRole
	AdministratorRole
)

func (r PasswordRole) ToString() string {
	switch r {
	case ReaderRole:
		return "reader"
	case WriterRole:
		return "writer"
	case ReadWriterRole:
		return "readwriter"
	case AdministratorRole:
		return "admin"
	}
	return ""
}

func RoleFromString(r string) (PasswordRole, error) {
	role := strings.ToLower(r)
	switch role {
	case "reader":
		return ReaderRole, nil
	case "writer":
		return WriterRole, nil
	case "readwriter":
		return ReadWriterRole, nil
	case "admin":
		return AdministratorRole, nil
	}

	return 0, fmt.Errorf("invalid role [%v] requested", r)
}

// ResolveAccessRole picks the credential access level from --role and --replica,
// using defaultRole when neither is set (shell uses AdministratorRole; sql uses ReaderRole).
func ResolveAccessRole(roleFlag string, replica bool, defaultRole PasswordRole) (PasswordRole, error) {
	if roleFlag != "" {
		return RoleFromString(roleFlag)
	}
	if replica {
		return ReaderRole, nil
	}
	return defaultRole, nil
}

// PostgresInheritedRoles maps --role to Postgres inherited roles (used by shell and sql).
// MySQL/Vitess uses branch passwords via passwordutil instead — same --role flag, different API.
func PostgresInheritedRoles(role PasswordRole) (inherited []string, successor string) {
	switch role {
	case ReaderRole:
		return []string{"pg_read_all_data"}, ""
	case WriterRole:
		return []string{"pg_write_all_data"}, ""
	case ReadWriterRole:
		return []string{"pg_read_all_data", "pg_write_all_data"}, ""
	case AdministratorRole:
		return []string{"postgres"}, "postgres"
	default:
		return nil, ""
	}
}

// Helper is passed to every single command and is used by individual
// subcommands.
type Helper struct {
	// Config contains globally sourced configuration
	Config *config.Config

	ConfigFS *config.ConfigFS

	// Client returns the PlanetScale API client
	Client func() (*ps.Client, error)

	// Printer is used to print output of a command to stdout.
	Printer *printer.Printer

	// bebug defines the debug mode
	debug *bool
}

func (h *Helper) SetDebug(debug *bool) {
	h.debug = debug
}

func (h *Helper) Debug() bool { return *h.debug }

// required arguments are not available.
func RequiredArgs(reqArgs ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		n := len(reqArgs)
		if len(args) >= n {
			return nil
		}

		missing := reqArgs[len(args):]

		a := fmt.Sprintf("arguments <%s>", strings.Join(missing, ", "))
		if len(missing) == 1 {
			a = fmt.Sprintf("argument <%s>", missing[0])
		}

		return fmt.Errorf("missing %s \n\n%s", a, cmd.UsageString())
	}
}

func ExactArgs(reqArgs ...string) cobra.PositionalArgs {
	required := RequiredArgs(reqArgs...)

	return func(cmd *cobra.Command, args []string) error {
		if err := required(cmd, args); err != nil {
			return err
		}

		return cobra.ExactArgs(len(reqArgs))(cmd, args)
	}
}

// Cobra only prints Deprecated for the command being run, so subcommands of a deprecated group need this.
func WarnDeprecated(name, message string, next func(cmd *cobra.Command, args []string) error) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		fmt.Fprintf(cmd.ErrOrStderr(), "Command %q is deprecated, %s\n", name, message)
		return next(cmd, args)
	}
}

// CheckAuthentication checks whether the user is authenticated and returns a
// actionable error message.
func CheckAuthentication(cfg *config.Config) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := cfg.LoadAccessToken(); err != nil {
			return err
		}
		if err := cfg.IsAuthenticated(); err != nil {
			if commandFormat(cmd) == printer.JSON.String() {
				resp := struct {
					Status            string              `json:"status"`
					Authenticated     bool                `json:"authenticated"`
					Code              string              `json:"code"`
					Error             string              `json:"error"`
					AgentGuideCommand string              `json:"agent_guide_command"`
					Issues            []map[string]string `json:"issues"`
					NextSteps         []string            `json:"next_steps"`
				}{
					Status:            "action_required",
					Authenticated:     false,
					Code:              "NO_AUTH",
					Error:             err.Error(),
					AgentGuideCommand: AgentGuideCmd(),
					Issues: []map[string]string{
						{
							"code":        "NO_AUTH",
							"message":     err.Error(),
							"remediation": "Run `pscale auth login --format json`",
						},
					},
					NextSteps: []string{
						AgentAuthLoginCmd(),
						AgentAuthCheckCmd(),
					},
				}
				buf, marshalErr := json.MarshalIndent(resp, "", "  ")
				if marshalErr != nil {
					return marshalErr
				}
				fmt.Fprintln(os.Stdout, string(buf))
				return JSONReportedError(ActionRequestedExitCode)
			}
			return fmt.Errorf("%s\nError: %s", WarnAuthMessage, err.Error())
		}

		return nil
	}
}

func commandFormat(cmd *cobra.Command) string {
	if flag := cmd.Flag("format"); flag != nil {
		return flag.Value.String()
	}
	return printer.Human.String()
}

// NewZapLogger returns a logger to be used with the sql-proxy. By default it
// only outputs error leveled messages, unless debug is true.
func NewZapLogger(debug bool) *zap.Logger {
	encoderCfg := zapcore.EncoderConfig{
		MessageKey:     "msg",
		LevelKey:       "level",
		NameKey:        "logger",
		TimeKey:        "T",
		EncodeLevel:    zapcore.LowercaseColorLevelEncoder,
		EncodeTime:     zapcore.RFC3339TimeEncoder,
		EncodeDuration: zapcore.StringDurationEncoder,
	}

	level := zap.ErrorLevel
	if debug {
		level = zap.DebugLevel
	}

	logger := zap.New(zapcore.NewCore(zapcore.NewConsoleEncoder(encoderCfg), os.Stdout, level))

	return logger
}

// IsUnderHomebrew checks whether the given binary is under the homebrew path.
// copied from: https://github.com/cli/cli/blob/trunk/cmd/gh/main.go#L298
func IsUnderHomebrew(binpath string) bool {
	if binpath == "" {
		return false
	}

	brewExe, err := exec.LookPath("brew")
	if err != nil {
		return false
	}

	brewPrefixBytes, err := exec.Command(brewExe, "--prefix").Output()
	if err != nil {
		return false
	}

	brewBinPrefix := filepath.Join(strings.TrimSpace(string(brewPrefixBytes)), "bin") + string(filepath.Separator)
	return strings.HasPrefix(binpath, brewBinPrefix)
}

// HasHomebrew check whether the user has installed brew
func HasHomebrew() bool {
	_, err := exec.LookPath("brew")
	return err == nil
}

// MySQL 5.7 and older report the server version after "Distrib", not "Ver".
var versionRegex = regexp.MustCompile(`(?:Ver|Distrib) ([0-9]+)\.([0-9]+)\.([0-9]+)`)

// MySQLClientPath checks whether the 'mysql' client exists and returns the
// path to the binary. The returned error contains instructions to install the
// client.
func MySQLClientPath() (string, mysql.AuthMethodDescription, error) {
	// 'brew install mysql-client' installs the client into an unusual path
	// https://docs.brew.sh/FAQ#why-should-i-install-homebrew-in-the-default-location
	var homebrewPrefix string
	switch runtime.GOOS {
	case "darwin":
		homebrewPrefix = "/usr/local"
		if runtime.GOARCH == "arm64" {
			homebrewPrefix = "/opt/homebrew"
		}
	case "linux":
		homebrewPrefix = "/home/linuxbrew/.linuxbrew"
	}

	authMethod := mysql.CachingSha2Password
	oldpath := os.Getenv("PATH")
	newpath := homebrewPrefix + "/opt/mysql-client/bin/" +
		homebrewPrefix + "/opt/mysql/bin/" +
		string(os.PathListSeparator) + oldpath
	defer func() {
		if err := os.Setenv("PATH", oldpath); err != nil {
			fmt.Println("failed to restore PATH", err)
		}
	}()

	if err := os.Setenv("PATH", newpath); err != nil {
		return "", authMethod, err
	}

	path, err := exec.LookPath("mysql")
	if err != nil {
		return installInstructions("couldn't find the 'mysql' command-line tool required to run this command.", "mysql-client@8.4")
	}

	cmd := exec.Command("mysql", "--version")
	out, err := cmd.Output()
	if err != nil {
		return "", authMethod, fmt.Errorf("failed to run 'mysql --version': %w", err)
	}

	authMethod, err = authMethodForClientVersion(string(out))
	if err != nil {
		return "", authMethod, err
	}

	return path, authMethod, nil
}

// authMethodForClientVersion picks the auth method the local proxy should offer
// based on the output of 'mysql --version'.
func authMethodForClientVersion(out string) (mysql.AuthMethodDescription, error) {
	// Some distros (e.g. Arch Linux) ship MariaDB's client as 'mysql'. Its version
	// numbers don't track MySQL's, and it defaults to mysql_native_password.
	if strings.Contains(out, "MariaDB") {
		return mysql.MysqlNativePassword, nil
	}

	v := versionRegex.FindStringSubmatch(out)
	if len(v) != 4 {
		return mysql.CachingSha2Password, fmt.Errorf("could not parse server version from: %s", out)
	}
	major, err := strconv.Atoi(v[1])
	if err != nil {
		return mysql.CachingSha2Password, fmt.Errorf("could not parse server version from: %s", out)
	}

	if major < 8 {
		return mysql.MysqlNativePassword, nil
	}

	return mysql.CachingSha2Password, nil
}

func installInstructions(msg, pkg string) (string, mysql.AuthMethodDescription, error) {
	installURL := "https://planetscale.com/docs/reference/planetscale-environment-setup"

	switch runtime.GOOS {
	case "darwin":
		if HasHomebrew() {
			return "", mysql.CachingSha2Password, fmt.Errorf("%s\nTo install, run: brew install %s", msg, pkg)
		}

		installURL = "https://planetscale.com/docs/reference/planetscale-environment-setup#macos-instructions"
	case "linux":
		installURL = "https://planetscale.com/docs/reference/planetscale-environment-setup#linux-instructions"
	case "windows":
		installURL = "https://planetscale.com/docs/reference/planetscale-environment-setup#windows-instructions"
	}

	return "", mysql.CachingSha2Password, fmt.Errorf("%s\nTo install, follow the instructions: %s", msg, installURL)
}

func PostgreSQLClientPath() (string, error) {
	// Look for psql-17 first, then fall back to psql
	for _, cmd := range []string{"psql-17", "psql"} {
		path, err := exec.LookPath(cmd)
		if err == nil {
			// Verify it's a working PostgreSQL client
			cmd := exec.Command(path, "--version")
			out, err := cmd.Output()
			if err != nil {
				continue
			}

			// Check if it's PostgreSQL (not just any psql)
			if strings.Contains(string(out), "PostgreSQL") {
				return path, nil
			}
		}
	}

	_, _, e := installInstructions("couldn't find the 'psql' command-line tool required to run this command.", "postgresql@17")
	return "", e
}

func ParseSSLMode(sslMode string) ps.ExternalDataSourceSSLVerificationMode {
	switch sslMode {
	case "disabled":
		return ps.SSLModeDisabled
	case "preferred":
		return ps.SSLModePreferred
	case "required":
		return ps.SSLModeRequired
	case "verify_ca":
		return ps.SSLModeVerifyCA
	default:
		return ps.SSLModeVerifyIdentity
	}
}

func TimeToMilliseconds(t time.Time) int64 {
	return t.UTC().UnixNano() / (int64(time.Millisecond) / int64(time.Nanosecond))
}

func DeployRequestBranchToNumber(ctx context.Context, client *ps.Client, organization string, database string, branch string, state string) (uint64, error) {
	deployRequests, err := client.DeployRequests.List(ctx, &ps.ListDeployRequestsRequest{
		Organization: organization,
		Database:     database,
		Branch:       branch,
		State:        state,
	})
	if err != nil {
		switch ErrCode(err) {
		case ps.ErrNotFound:
			return 0, fmt.Errorf("database %s does not exist in organization %s",
				printer.BoldBlue(database), printer.BoldBlue(organization))
		default:
			return 0, HandleError(err)
		}
	}

	// if there are no deploy requests, return an error
	if len(deployRequests) == 0 {
		return 0, fmt.Errorf("no deploy requests found for branch %s", printer.BoldBlue(branch))
	}

	return deployRequests[0].Number, nil
}

func ToClusterSizeSlug(c string) string {
	return strings.ReplaceAll(c, "_", "-")
}

// ToSizeSKUName converts a user-facing size slug (PS-10, NKR-5) to the API
// SKU name (PS_10, NKR_5).
func ToSizeSKUName(c string) string {
	return strings.ReplaceAll(c, "-", "_")
}

const (
	ConfigProfileSizeFlagHelp = "For Neki backup restores, size and replica count for one configuration profile as name=<profile>[,cluster-size=<size>][,replicas=<n>]. Repeatable. Omitted profiles inherit the source. List names with 'pscale branch config-profile list' on the source branch."
	RouterSizeFlagHelp        = "For Neki backup restores, size and replica count for one router as name=<router>[,size=<sku>][,replicas-per-cell=<n>]. Repeatable. Omitted routers inherit the source. List names with 'pscale branch router list' on the source branch."
)

// EnsureNekiRestoreSizing rejects --config-profile/--router unless this is a Neki backup restore.
func EnsureNekiRestoreSizing(kind ps.DatabaseEngine, restoring, seedData, hasFlags bool) error {
	if !hasFlags {
		return nil
	}
	if kind != ps.DatabaseEngineNeki {
		return fmt.Errorf("--config-profile and --router are only supported for Neki backup restores")
	}
	if !restoring {
		return fmt.Errorf("--config-profile and --router can only be used when restoring a backup")
	}
	if seedData {
		return fmt.Errorf("--config-profile and --router are not supported with --seed-data")
	}
	return nil
}

// ParseConfigurationProfileSizes parses repeatable --config-profile flags.
func ParseConfigurationProfileSizes(raw []string) ([]ps.ConfigurationProfileSize, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]ps.ConfigurationProfileSize, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, s := range raw {
		entry, err := parseConfigurationProfileSize(s)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[entry.Name]; ok {
			return nil, fmt.Errorf("duplicate --config-profile name %q", entry.Name)
		}
		seen[entry.Name] = struct{}{}
		out = append(out, entry)
	}
	return out, nil
}

func parseConfigurationProfileSize(s string) (ps.ConfigurationProfileSize, error) {
	var entry ps.ConfigurationProfileSize
	hasOverride := false
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return entry, fmt.Errorf("invalid --config-profile %q: expected name=<profile>[,cluster-size=<size>][,replicas=<n>]", s)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "name":
			entry.Name = v
		case "cluster-size":
			if v == "" {
				return entry, fmt.Errorf("invalid --config-profile %q: cluster-size must not be empty", s)
			}
			entry.ClusterSize = ToSizeSKUName(v)
			hasOverride = true
		case "replicas":
			n, err := strconv.Atoi(v)
			if err != nil {
				return entry, fmt.Errorf("invalid --config-profile %q: replicas must be an integer", s)
			}
			entry.Replicas = &n
			hasOverride = true
		default:
			return entry, fmt.Errorf("unknown --config-profile field %q in %q: valid fields are name, cluster-size, replicas", k, s)
		}
	}
	if entry.Name == "" {
		return entry, fmt.Errorf("--config-profile %q is missing required field name", s)
	}
	if !hasOverride {
		return entry, fmt.Errorf("--config-profile %q must set cluster-size and/or replicas", s)
	}
	return entry, nil
}

// ParseRouterSizes parses repeatable --router flags.
func ParseRouterSizes(raw []string) ([]ps.RouterSize, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]ps.RouterSize, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, s := range raw {
		entry, err := parseRouterSize(s)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[entry.Name]; ok {
			return nil, fmt.Errorf("duplicate --router name %q", entry.Name)
		}
		seen[entry.Name] = struct{}{}
		out = append(out, entry)
	}
	return out, nil
}

func parseRouterSize(s string) (ps.RouterSize, error) {
	var entry ps.RouterSize
	hasOverride := false
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return entry, fmt.Errorf("invalid --router %q: expected name=<router>[,size=<sku>][,replicas-per-cell=<n>]", s)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "name":
			entry.Name = v
		case "size":
			if v == "" {
				return entry, fmt.Errorf("invalid --router %q: size must not be empty", s)
			}
			entry.RouterSize = ToSizeSKUName(v)
			hasOverride = true
		case "replicas-per-cell":
			n, err := strconv.Atoi(v)
			if err != nil {
				return entry, fmt.Errorf("invalid --router %q: replicas-per-cell must be an integer", s)
			}
			entry.ReplicasPerCell = &n
			hasOverride = true
		default:
			return entry, fmt.Errorf("unknown --router field %q in %q: valid fields are name, size, replicas-per-cell", k, s)
		}
	}
	if entry.Name == "" {
		return entry, fmt.Errorf("--router %q is missing required field name", s)
	}
	if !hasOverride {
		return entry, fmt.Errorf("--router %q must set size and/or replicas-per-cell", s)
	}
	return entry, nil
}

// ApplyNekiRestoreSizing copies parsed --config-profile/--router flags onto a branch create request.
func ApplyNekiRestoreSizing(req *ps.CreatePostgresBranchRequest, configProfiles, routers []string) error {
	profiles, err := ParseConfigurationProfileSizes(configProfiles)
	if err != nil {
		return err
	}
	routerSizes, err := ParseRouterSizes(routers)
	if err != nil {
		return err
	}
	req.ConfigurationProfileSizes = profiles
	req.RouterSizes = routerSizes
	return nil
}

func SnakeToSentenceCase(s string) string {
	titleCaser := cases.Title(language.English)

	words := strings.Split(s, "_")
	if len(words) > 0 {
		words[0] = titleCaser.String(words[0])
	}

	return strings.Join(words, " ")
}

// ParseDuration extends time.ParseDuration with a "d" unit that is not
// permitted by the Go standard library. For more information, see:
// https://github.com/golang/go/issues/11473.
func ParseDuration(s string) (time.Duration, error) {
	// This is a very rudimentary parser; just look for a single rune suffix and
	// match on that using the generally accepted definitions of "day" with no
	// accounting for leap seconds.
	//
	// If these edge cases matter, users can always perform the math and enter
	// an absolute TTL in seconds.
	var multiplier time.Duration
	switch s[len(s)-1] {
	case 'd':
		multiplier = 24 * time.Hour
	default:
		return time.ParseDuration(s)
	}

	v, err := strconv.Atoi(s[:len(s)-1])
	if err != nil {
		return 0, err
	}

	return time.Duration(v) * multiplier, nil
}

// TTLFlag is a pflag.Value specialized for parsing TTL durations which may or
// may not have an accompanying time unit.
type TTLFlag struct{ Value time.Duration }

var _ pflag.Value = &TTLFlag{}

func (f *TTLFlag) String() string { return f.Value.String() }
func (f *TTLFlag) Type() string   { return "duration" }

func (f *TTLFlag) Set(value string) error {
	if value == "" {
		// Empty string or undefined.
		return f.set(0 * time.Second)
	}

	if d, err := ParseDuration(value); err == nil {
		// Valid stdlib duration.
		return f.set(d)
	}

	// Fall back to parsing a bare integer in seconds for CLI compatibility.
	i, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("cannot parse %q as TTL in seconds", value)
	}

	return f.set(time.Duration(i) * time.Second)
}

// set sets d into f after performing validation.
func (f *TTLFlag) set(d time.Duration) error {
	switch {
	case d < 0:
		return errors.New("TTL cannot be negative")
	case d.Round(time.Second) != d:
		return errors.New("TTL must be defined in increments of 1 second")
	default:
		f.Value = d
		return nil
	}
}
