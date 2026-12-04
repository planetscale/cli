package config

import (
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
	dpopKeyringKey    = "dpop-key"
	dpopKeyringLabel  = "PlanetScale CLI DPoP Key"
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

	loadAccessToken func() (string, error)
	loadDPoPKey     func() (*dpop.Key, error)

	// Project Configuration
	Database string
	Branch   string
}

func New() *Config {
	return &Config{
		BaseURL:         ps.DefaultBaseURL,
		loadAccessToken: sync.OnceValues(readAccessToken),
		loadDPoPKey:     sync.OnceValues(readDPoPKey),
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
	token, err := c.loadAccessToken()
	if err != nil {
		return err
	}
	var key *dpop.Key
	if token != "" && c.loadDPoPKey != nil {
		key, err = c.loadDPoPKey()
		if err != nil {
			return err
		}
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

// WriteAccessToken stores a bearer access token and removes any DPoP key left
// from a previous login.
func WriteAccessToken(accessToken string) error {
	if err := writeAccessToken(accessToken); err != nil {
		return err
	}
	return deleteDPoPKey()
}

// WriteDPoPAccessToken stores an access token together with the DPoP key it is
// bound to.
func WriteDPoPAccessToken(accessToken string, key *dpop.Key) error {
	if err := writeAccessToken(accessToken); err != nil {
		return err
	}
	return writeDPoPKey(key)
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

// DeleteAccessToken removes the stored access token and its DPoP key.
func DeleteAccessToken() error {
	if err := deleteDPoPKey(); err != nil {
		return err
	}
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

// writePrivateFile writes data to path with tokenFileMode, tightening the
// permissions of an existing file before any data is written to it.
func writePrivateFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, tokenFileMode)
	if err != nil {
		return err
	}
	if err := f.Chmod(tokenFileMode); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func dpopKeyPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, dpopKeyringKey), nil
}

func writeDPoPKey(key *dpop.Key) error {
	data, err := key.MarshalPEM()
	if err != nil {
		return err
	}
	ring, err := openKeyring()
	if errors.Is(err, keyring.ErrNoAvailImpl) {
		path, err := dpopKeyPath()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o771); err != nil {
			return errors.New("error creating config directory")
		}
		if err := writePrivateFile(path, data); err != nil {
			return fmt.Errorf("error writing DPoP key: %w", err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	return ring.Set(keyring.Item{
		Key:   dpopKeyringKey,
		Data:  data,
		Label: dpopKeyringLabel,
	})
}

// readDPoPKey returns the key the stored access token is bound to. When a
// keyring is available but holds no key, it falls back to the key file so a
// token migrated from disk to the keyring keeps its binding.
func readDPoPKey() (*dpop.Key, error) {
	ring, err := openKeyring()
	if err != nil && !errors.Is(err, keyring.ErrNoAvailImpl) {
		return nil, err
	}
	if err == nil {
		item, err := ring.Get(dpopKeyringKey)
		if err == nil {
			return dpop.ParseKey(item.Data)
		}
		if !errors.Is(err, keyring.ErrKeyNotFound) {
			return nil, err
		}
	}
	path, err := dpopKeyPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return dpop.ParseKey(data)
}

// deleteDPoPKey removes the stored DPoP key from the keyring and the key file.
func deleteDPoPKey() error {
	path, err := dpopKeyPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("error removing DPoP key file: %w", err)
	}
	ring, err := openKeyring()
	if errors.Is(err, keyring.ErrNoAvailImpl) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := ring.Remove(dpopKeyringKey); err != nil && !errors.Is(err, keyring.ErrKeyNotFound) {
		return err
	}
	return nil
}
