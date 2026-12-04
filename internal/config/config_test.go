package config

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/99designs/keyring"
	"github.com/mitchellh/go-homedir"
	"github.com/planetscale/cli/internal/dpop"
)

func TestAccessTokenLookupCached(t *testing.T) {
	lookupErr := errors.New("keychain access denied")
	for _, tt := range []struct {
		name  string
		token string
		err   error
	}{
		{name: "token", token: "stored-token"},
		{name: "empty"},
		{name: "failure", err: lookupErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			cfg := New()
			cfg.loadAccessToken = sync.OnceValues(func() (string, error) {
				calls++
				return tt.token, tt.err
			})
			if calls != 0 {
				t.Fatal("constructor loaded credentials")
			}
			for range 2 {
				if err := cfg.LoadAccessToken(); !errors.Is(err, tt.err) {
					t.Fatalf("LoadAccessToken error = %v, want %v", err, tt.err)
				}
				if _, err := cfg.NewClientFromConfig(); tt.err != nil && !errors.Is(err, tt.err) {
					t.Fatalf("NewClientFromConfig error = %v, want %v", err, tt.err)
				}
				if err := cfg.IsAuthenticated(); tt.err != nil && !errors.Is(err, tt.err) {
					t.Fatalf("IsAuthenticated error = %v, want %v", err, tt.err)
				}
			}
			if calls != 1 {
				t.Fatalf("credential lookups = %d, want 1", calls)
			}
			if cfg.AccessToken != tt.token {
				t.Fatalf("access token = %q, want %q", cfg.AccessToken, tt.token)
			}
		})
	}
}

func TestExplicitCredentialsSkipAccessTokenLookup(t *testing.T) {
	for _, tt := range []struct {
		name, token, serviceID, serviceToken string
		invalid                              bool
	}{
		{name: "api token", token: "explicit-token"},
		{name: "service token", serviceID: "id", serviceToken: "secret"},
		{name: "missing service secret", serviceID: "id", invalid: true},
		{name: "missing service id", serviceToken: "secret", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := New()
			cfg.AccessToken, cfg.ServiceTokenID, cfg.ServiceToken = tt.token, tt.serviceID, tt.serviceToken
			cfg.loadAccessToken = func() (string, error) {
				t.Fatal("explicit credentials opened the keychain")
				return "", nil
			}
			if err := cfg.LoadAccessToken(); err != nil {
				t.Fatal(err)
			}
			if err := cfg.IsAuthenticated(); (err != nil) != tt.invalid {
				t.Fatalf("IsAuthenticated error = %v, invalid = %v", err, tt.invalid)
			}
			if _, err := cfg.NewClientFromConfig(); (err != nil) != tt.invalid {
				t.Fatalf("NewClientFromConfig error = %v, invalid = %v", err, tt.invalid)
			}
		})
	}
}

func TestStoredAccessTokenLoadsWithServiceToken(t *testing.T) {
	cfg := New()
	cfg.ServiceTokenID, cfg.ServiceToken = "id", "secret"
	cfg.loadAccessToken = func() (string, error) { return "stored-token", nil }
	if err := cfg.LoadAccessToken(); err != nil {
		t.Fatal(err)
	}
	if cfg.AccessToken != "" {
		t.Fatalf("LoadAccessToken loaded %q despite service token", cfg.AccessToken)
	}
	if err := cfg.LoadStoredAccessToken(); err != nil {
		t.Fatal(err)
	}
	if cfg.AccessToken != "stored-token" {
		t.Fatalf("access token = %q, want stored-token", cfg.AccessToken)
	}
}

func TestStoredAccessTokenLoadsDPoPKey(t *testing.T) {
	key, err := dpop.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	cfg := New()
	cfg.loadAccessToken = func() (string, error) { return "stored-token", nil }
	cfg.loadDPoPKey = func() (*dpop.Key, error) { return key, nil }
	if err := cfg.LoadStoredAccessToken(); err != nil {
		t.Fatal(err)
	}
	if cfg.DPoPKey != key {
		t.Fatal("LoadStoredAccessToken did not set DPoPKey")
	}

	cfg = New()
	cfg.AccessToken = "explicit-token"
	cfg.loadDPoPKey = func() (*dpop.Key, error) {
		t.Fatal("loadDPoPKey called for an explicit access token")
		return nil, nil
	}
	if err := cfg.LoadStoredAccessToken(); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteAccessTokenRemovesUnreadableTokenFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	homedir.Reset()
	t.Cleanup(homedir.Reset)
	ring := keyring.NewArrayKeyring(nil)
	original := openKeyring
	openKeyring = func() (keyring.Keyring, error) { return ring, nil }
	t.Cleanup(func() { openKeyring = original })

	tokenPath := filepath.Join(home, ".config", "planetscale", "access-token")
	if err := os.MkdirAll(tokenPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := readAccessToken(); err == nil {
		t.Fatal("readAccessToken succeeded on an unreadable token file")
	}
	if err := DeleteAccessToken(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tokenPath); !os.IsNotExist(err) {
		t.Fatalf("token file still exists: %v", err)
	}
	if token, err := readAccessToken(); token != "" || err != nil {
		t.Fatalf("readAccessToken = %q, %v after delete", token, err)
	}
}

func useTestCredentialStore(t *testing.T, ring keyring.Keyring) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	homedir.Reset()
	t.Cleanup(homedir.Reset)
	original := openKeyring
	openKeyring = func() (keyring.Keyring, error) {
		if ring == nil {
			return nil, keyring.ErrNoAvailImpl
		}
		return ring, nil
	}
	t.Cleanup(func() { openKeyring = original })
	return filepath.Join(home, ".config", "planetscale")
}

func TestDPoPKeyFollowsAccessToken(t *testing.T) {
	for name, ring := range map[string]keyring.Keyring{
		"keyring": keyring.NewArrayKeyring(nil),
		"file":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			useTestCredentialStore(t, ring)
			key, err := dpop.NewKey()
			if err != nil {
				t.Fatal(err)
			}

			if err := WriteDPoPAccessToken("bound", key); err != nil {
				t.Fatal(err)
			}
			if got, err := readDPoPKey(); err != nil || got == nil {
				t.Fatalf("readDPoPKey after DPoP login = %v, %v", got, err)
			}

			if err := WriteAccessToken("bearer"); err != nil {
				t.Fatal(err)
			}
			if got, err := readDPoPKey(); err != nil || got != nil {
				t.Fatalf("readDPoPKey after bearer login = %v, %v", got, err)
			}

			if err := WriteDPoPAccessToken("bound", key); err != nil {
				t.Fatal(err)
			}
			if err := DeleteAccessToken(); err != nil {
				t.Fatal(err)
			}
			if got, err := readDPoPKey(); err != nil || got != nil {
				t.Fatalf("readDPoPKey after logout = %v, %v", got, err)
			}
		})
	}
}

func TestDPoPKeyReadFromFileWhenKeyringLacksIt(t *testing.T) {
	ring := keyring.NewArrayKeyring(nil)
	dir := useTestCredentialStore(t, ring)
	key, err := dpop.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	data, err := key.MarshalPEM()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, dpopKeyringKey), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readDPoPKey(); err != nil || got == nil {
		t.Fatalf("readDPoPKey = %v, %v", got, err)
	}
}

func TestStoredAccessTokenNotSetWhenDPoPKeyFails(t *testing.T) {
	cfg := New()
	cfg.loadAccessToken = func() (string, error) { return "stored-token", nil }
	cfg.loadDPoPKey = func() (*dpop.Key, error) { return nil, errors.New("bad key") }
	if err := cfg.LoadStoredAccessToken(); err == nil {
		t.Fatal("LoadStoredAccessToken succeeded with an unreadable DPoP key")
	}
	if cfg.AccessToken != "" {
		t.Fatal("AccessToken set despite DPoP key failure")
	}
}

func TestDPoPKeyFileTightensPermissions(t *testing.T) {
	dir := useTestCredentialStore(t, nil)
	path := filepath.Join(dir, dpopKeyringKey)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	key, err := dpop.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeDPoPKey(key); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != tokenFileMode {
		t.Fatalf("key file mode = %o, want %o", mode, tokenFileMode)
	}
}
