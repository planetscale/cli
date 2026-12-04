package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/99designs/keyring"
	"github.com/planetscale/cli/internal/dpop"
	ps "github.com/planetscale/cli/internal/planetscale"

	"github.com/mitchellh/go-homedir"
	exec "golang.org/x/sys/execabs"
)

const (
	defaultConfigPath = "~/.config/planetscale"
	projectConfigName = ".pscale.yml"
	configName        = "pscale.yml"
	keyringService    = "pscale"
	keyringKey        = "access-token"
	keyringLabel      = "PlanetScale CLI Access Token"
	tokenFileMode     = 0o600
)

// Config is dynamically sourced from various files and environment variables.
type Config struct {
	AccessToken  string
	BaseURL      string
	Organization string

	ServiceTokenID string
	ServiceToken   string

	// DPoPKey is set when the stored access token is bound to a DPoP key.
	DPoPKey *dpop.Key

	// loadAccessToken returns the stored credential, which is either a bearer
	// token or a DPoP token paired with its key (see decodeCredential).
	loadAccessToken func() (string, error)

	// Project Configuration
	Database string
	Branch   string
}

func New() *Config {
	return &Config{
		BaseURL:         ps.DefaultBaseURL,
		loadAccessToken: sync.OnceValues(readAccessToken),
	}
}

// LoadAccessToken fills AccessToken from credential storage unless explicit
// credentials were provided.
func (c *Config) LoadAccessToken() error {
	if c.ServiceTokenID != "" || c.ServiceToken != "" {
		return nil
	}
	return c.LoadStoredAccessToken()
}

// LoadStoredAccessToken fills AccessToken from credential storage unless an
// access token was provided, even when service token credentials are set.
func (c *Config) LoadStoredAccessToken() error {
	if c.AccessToken != "" || c.loadAccessToken == nil {
		return nil
	}
	stored, err := c.loadAccessToken()
	if err != nil {
		return err
	}
	token, key, err := decodeCredential(stored)
	if err != nil {
		return err
	}
	c.AccessToken = token
	c.DPoPKey = key
	return nil
}

func (c *Config) IsAuthenticated() error {
	if (c.ServiceToken == "" && c.ServiceTokenID != "") || (c.ServiceToken != "" && c.ServiceTokenID == "") {
		return errors.New("both --service-token and --service-token-id are required for service token authentication")
	}

	if c.ServiceTokenIsSwapped() {
		return errors.New("it looks like you swapped the --service-token and --service-token-id values")
	}

	if c.ServiceTokenIsSet() {
		return nil
	}
	if err := c.LoadAccessToken(); err != nil {
		return err
	}

	if c.AccessToken == "" {
		return errors.New("you must run 'pscale auth login' to authenticate before using this command")
	}

	return nil
}

func (c *Config) ServiceTokenIsSet() bool {
	return c.ServiceToken != "" && c.ServiceTokenID != ""
}

func (c *Config) ServiceTokenIsSwapped() bool {
	return strings.HasPrefix(c.ServiceTokenID, "pscale_tkn_") && len(c.ServiceToken) == 12
}

// NewClientFromConfig creates a PlanetScale API client from our configuration
func (c *Config) NewClientFromConfig(clientOpts ...ps.ClientOption) (*ps.Client, error) {
	opts := []ps.ClientOption{
		ps.WithBaseURL(c.BaseURL),
	}

	if (c.ServiceToken == "" && c.ServiceTokenID != "") || (c.ServiceToken != "" && c.ServiceTokenID == "") {
		return nil, errors.New("both --service-token and --service-token-id are required for service token authentication")
	}

	if c.ServiceTokenIsSet() {
		opts = append(opts, ps.WithServiceToken(c.ServiceTokenID, c.ServiceToken))
	} else {
		if err := c.LoadAccessToken(); err != nil {
			return nil, err
		}
		if c.DPoPKey != nil {
			opts = append(opts, ps.WithDPoPAccessToken(c.AccessToken, c.DPoPKey))
		} else {
			opts = append(opts, ps.WithAccessToken(c.AccessToken))
		}
	}
	opts = append(opts, clientOpts...)

	return ps.NewClient(opts...)
}

// ConfigDir is the directory for PlanetScale config.
func ConfigDir() (string, error) {
	dir, err := homedir.Expand(defaultConfigPath)
	if err != nil {
		return "", fmt.Errorf("can't expand path %q: %s", defaultConfigPath, err)
	}

	return dir, nil
}

// ProjectConfigPath returns the path of a configuration inside a Git
// repository.
func ProjectConfigPath() (string, error) {
	basePath, err := RootGitRepoDir()
	if err == nil {
		return filepath.Join(basePath, projectConfigName), nil
	}
	return filepath.Join("", projectConfigName), nil
}

// LocalDir returns the path within the current working directory
func LocalDir() (string, error) {
	localDir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return localDir, nil
}

func RootGitRepoDir() (string, error) {
	tl := []string{"rev-parse", "--show-toplevel"}
	out, err := exec.Command("git", tl...).CombinedOutput()
	if err != nil {
		return "", errors.New("unable to find git root directory")
	}

	return strings.TrimSuffix(string(out), "\n"), nil
}

func ProjectConfigFile() string {
	return projectConfigName
}

func readAccessToken() (string, error) {
	ring, err := openKeyring()

	if errors.Is(err, keyring.ErrNoAvailImpl) {
		accessToken, tokenErr := readAccessTokenPath()
		// Token not existing means we're not authenticated.
		if os.IsNotExist(tokenErr) {
			return "", nil
		}
		return string(accessToken), tokenErr
	}

	item, err := ring.Get(keyringKey)
	if err == nil {
		// We're shipping this first without removing the
		// existing token file. Once we're confident that
		// the keyring works well, we can remove the token
		// from disk here.
		//path, err := accessTokenPath()
		//if err != nil {
		//	return "", err
		//}
		//err = os.Remove(path)
		//if err != nil {
		//	return "", err
		//}

		return string(item.Data), nil
	}

	if errors.Is(err, keyring.ErrKeyNotFound) {
		// Migrate to keychain
		accessToken, tokenErr := readAccessTokenPath()
		if tokenErr != nil && !os.IsNotExist(tokenErr) {
			return "", tokenErr
		}
		if len(accessToken) > 0 {
			return migrateAccessToken(ring, accessToken)
		}
		// Might need to improve this, but today the empty
		// token value represents no auth known, and we should
		// not error here since that breaks if you're not logged
		// in yet.
		return "", nil
	}

	return "", err
}

func migrateAccessToken(ring keyring.Keyring, accessToken []byte) (string, error) {
	err := ring.Set(keyring.Item{
		Key:   keyringKey,
		Data:  accessToken,
		Label: keyringLabel,
	})
	if err != nil {
		return "", err
	}

	path, err := accessTokenPath()
	if err == nil {
		fmt.Fprintf(os.Stderr, "Your access token has been migrated to your keyring.\n"+
			"In a future version we will remove the existing token located at: \n\n%s\n\n"+
			"If you want, you can manually delete the token file to complete the migration.\n\n", path)
	}

	return string(accessToken), nil
}

const dpopCredentialType = "dpop"

// dpopCredential is how a DPoP-bound access token is stored. The token and its
// key are kept in a single item so they are always replaced together.
type dpopCredential struct {
	Type        string `json:"type"`
	AccessToken string `json:"access_token"`
	DPoPKey     string `json:"dpop_key"`
}

// decodeCredential splits a stored credential into its access token and, for
// DPoP-bound tokens, the key. Bearer tokens are stored as the raw token.
func decodeCredential(stored string) (string, *dpop.Key, error) {
	if !strings.HasPrefix(stored, "{") {
		return stored, nil, nil
	}
	var cred dpopCredential
	if err := json.Unmarshal([]byte(stored), &cred); err != nil || cred.Type != dpopCredentialType || cred.AccessToken == "" {
		return "", nil, errors.New("stored credentials are not recognized; run 'pscale auth login' to authenticate again")
	}
	key, err := dpop.ParseKey([]byte(cred.DPoPKey))
	if err != nil {
		return "", nil, fmt.Errorf("error reading stored DPoP key: %w", err)
	}
	return cred.AccessToken, key, nil
}

// WriteAccessToken stores a bearer access token, replacing any stored
// credential.
func WriteAccessToken(accessToken string) error {
	return writeAccessToken(accessToken)
}

// WriteDPoPAccessToken stores an access token together with the DPoP key it is
// bound to, replacing any stored credential.
func WriteDPoPAccessToken(accessToken string, key *dpop.Key) error {
	pemKey, err := key.MarshalPEM()
	if err != nil {
		return err
	}
	data, err := json.Marshal(dpopCredential{
		Type:        dpopCredentialType,
		AccessToken: accessToken,
		DPoPKey:     string(pemKey),
	})
	if err != nil {
		return err
	}
	return writeAccessToken(string(data))
}

func writeAccessToken(accessToken string) error {
	ring, err := openKeyring()

	if errors.Is(err, keyring.ErrNoAvailImpl) {
		return writeAccessTokenPath(accessToken)
	}

	return ring.Set(keyring.Item{
		Key:   keyringKey,
		Data:  []byte(accessToken),
		Label: keyringLabel,
	})
}

// DeleteAccessToken removes the stored access token and any DPoP key bound to it.
func DeleteAccessToken() error {
	ring, err := openKeyring()

	if errors.Is(err, keyring.ErrNoAvailImpl) {
		return deleteAccessTokenPath()
	}

	// Remove the token file left by keyring migration so a later read
	// doesn't migrate it back or fail on it.
	if err := deleteAccessTokenFile(); err != nil {
		return err
	}
	err = ring.Remove(keyringKey)
	if err != nil && !errors.Is(err, keyring.ErrKeyNotFound) {
		return err
	}
	return nil
}

var openKeyring = func() (keyring.Keyring, error) {
	return keyring.Open(keyring.Config{
		AllowedBackends: []keyring.BackendType{
			keyring.SecretServiceBackend,
			keyring.KWalletBackend,
			keyring.KeychainBackend,
			keyring.WinCredBackend,
		},
		ServiceName:              keyringService,
		KeychainTrustApplication: true,
		KeychainSynchronizable:   true,
	})
}

func accessTokenPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, keyringKey), nil
}

func readAccessTokenPath() ([]byte, error) {
	var accessToken []byte
	tokenPath, err := accessTokenPath()
	if err != nil {
		return nil, err
	}

	stat, err := os.Stat(tokenPath)
	if err != nil {
		return nil, err
	} else {
		if stat.Mode()&^tokenFileMode != 0 {
			err = os.Chmod(tokenPath, tokenFileMode)
			if err != nil {
				log.Printf("Unable to change %v file mode to 0%o: %v", tokenPath, tokenFileMode, err)
			}
		}
		accessToken, err = os.ReadFile(tokenPath)
		if err != nil {
			return nil, err
		}
	}

	return accessToken, nil
}

func deleteAccessTokenFile() error {
	tokenPath, err := accessTokenPath()
	if err != nil {
		return err
	}

	err = os.Remove(tokenPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("error removing access token file: %w", err)
	}
	return nil
}

func deleteAccessTokenPath() error {
	if err := deleteAccessTokenFile(); err != nil {
		return err
	}

	configFile, err := DefaultConfigPath()
	if err != nil {
		return err
	}

	err = os.Remove(configFile)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("error removing default config file: %w", err)
		}
	}
	return nil
}

func writeAccessTokenPath(accessToken string) error {
	tokenPath, err := accessTokenPath()
	if err != nil {
		return err
	}

	configDir := filepath.Dir(tokenPath)

	_, err = os.Stat(configDir)
	if os.IsNotExist(err) {
		err := os.MkdirAll(configDir, 0o771)
		if err != nil {
			return errors.New("error creating config directory")
		}
	} else if err != nil {
		return err
	}

	if err := writePrivateFile(tokenPath, []byte(accessToken)); err != nil {
		return fmt.Errorf("error writing token: %w", err)
	}

	return nil
}

// writePrivateFile replaces path with data, readable only by the owner. The
// data is written to a temporary file that is renamed into place, so readers
// never observe a partially written file.
func writePrivateFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(tokenFileMode); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
